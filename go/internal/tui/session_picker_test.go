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

func TestFilterByID(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abc123", Title: "Fix auth bug", LastUpdated: "2h ago", MessageCount: 10},
	}
	filtered := FilterSessions(sessions, "ABC")
	if len(filtered) != 1 {
		t.Fatalf("expected 1 result, got %d", len(filtered))
	}
}

func TestFilterEmptyReturnsAll(t *testing.T) {
	sessions := []SessionEntry{
		{ID: "abc", Title: "test", LastUpdated: "now", MessageCount: 1},
	}
	filtered := FilterSessions(sessions, "")
	if len(filtered) != 1 {
		t.Fatalf("expected 1 result, got %d", len(filtered))
	}
}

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

func TestTruncateShortString(t *testing.T) {
	s := "hello"
	truncated := TruncateStr(s, 10)
	if truncated != "hello" {
		t.Errorf("expected 'hello', got %q", truncated)
	}
}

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

func TestGradientHeaderDefaultWidth(t *testing.T) {
	h := NewGradientHeader("Title", "", 0)
	rendered := h.Render()
	line := strings.Split(rendered, "\n")[0]
	if len([]rune(line)) != 60 {
		t.Errorf("expected width 60, got %d", len([]rune(line)))
	}
}
