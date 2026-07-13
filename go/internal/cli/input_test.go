// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package cli

import (
	"testing"
)

// TestParseInput_UserMessage verifies the behavior covered by parse input user message.
func TestParseInput_UserMessage(t *testing.T) {
	action, err := ParseInput("hello world")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	msg, ok := action.(*UserMessage)
	if !ok {
		t.Fatal("expected UserMessage")
	}
	if msg.Text != "hello world" {
		t.Errorf("expected 'hello world', got %q", msg.Text)
	}
}

// TestParseInput_EmptyInput verifies the behavior covered by parse input empty input.
func TestParseInput_EmptyInput(t *testing.T) {
	_, err := ParseInput("")
	if err == nil {
		t.Error("expected error for empty input")
	}
}

// TestParseInput_WhitespaceOnly verifies the behavior covered by parse input whitespace only.
func TestParseInput_WhitespaceOnly(t *testing.T) {
	_, err := ParseInput("   \n  ")
	if err == nil {
		t.Error("expected error for whitespace-only input")
	}
}

// TestParseInput_CompactCommand verifies the behavior covered by parse input compact command.
func TestParseInput_CompactCommand(t *testing.T) {
	action, err := ParseInput("/compact")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*CompactCommand); !ok {
		t.Fatal("expected CompactCommand")
	}

	action2, err := ParseInput("/COMPACT")
	if err != nil || action2 == nil {
		t.Fatal("case-insensitive compact should work")
	}
}

// TestParseInput_SessionNew verifies the behavior covered by parse input session new.
func TestParseInput_SessionNew(t *testing.T) {
	action, err := ParseInput("/session new")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*SessionNewCommand); !ok {
		t.Fatal("expected SessionNewCommand")
	}

	action2, err := ParseInput("/s n")
	if err != nil || action2 == nil {
		t.Fatal("short form /s n should work")
	}
}

// TestParseInput_SessionList verifies the behavior covered by parse input session list.
func TestParseInput_SessionList(t *testing.T) {
	action, err := ParseInput("/session list")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := action.(*SessionListCommand); !ok {
		t.Fatal("expected SessionListCommand")
	}

	action2, err := ParseInput("/s l")
	if err != nil || action2 == nil {
		t.Fatal("short form /s l should work")
	}
}

// TestParseInput_SessionShow verifies the behavior covered by parse input session show.
func TestParseInput_SessionShow(t *testing.T) {
	action, err := ParseInput("/session")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cmd, ok := action.(*SessionCommand)
	if !ok {
		t.Fatal("expected SessionCommand")
	}
	if cmd.Action != "show" {
		t.Errorf("expected action 'show', got %q", cmd.Action)
	}

	action2, err := ParseInput("/session foo")
	if action2 != nil {
		t.Error("unknown session subcommand should return nil action")
	}
}

// TestParseInput_Help verifies the behavior covered by parse input help.
func TestParseInput_Help(t *testing.T) {
	for _, cmd := range []string{"/help", "/h", "/?"} {
		action, err := ParseInput(cmd)
		if err != nil {
			t.Fatalf("unexpected error for %s: %v", cmd, err)
		}
		if _, ok := action.(*HelpCommand); !ok {
			t.Errorf("%s should return HelpCommand", cmd)
		}
	}
}

// TestParseInput_Quit verifies the behavior covered by parse input quit.
func TestParseInput_Quit(t *testing.T) {
	for _, cmd := range []string{"/quit", "/q", "/exit", "/e"} {
		action, err := ParseInput(cmd)
		if err != nil {
			t.Fatalf("unexpected error for %s: %v", cmd, err)
		}
		if _, ok := action.(*QuitCommand); !ok {
			t.Errorf("%s should return QuitCommand", cmd)
		}
	}
}

// TestParseInput_UnknownCommand verifies the behavior covered by parse input unknown command.
func TestParseInput_UnknownCommand(t *testing.T) {
	_, err := ParseInput("/unknown")
	if err == nil {
		t.Error("expected error for unknown command")
	}
}

// TestParseInput_MultiWordUserMessage verifies the behavior covered by parse input multi word
// user message.
func TestParseInput_MultiWordUserMessage(t *testing.T) {
	action, err := ParseInput("  hello   world  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	msg := action.(*UserMessage)
	if msg.Text != "hello   world" {
		t.Errorf("expected trimmed text 'hello   world', got %q", msg.Text)
	}
}

// TestParseInput_SlashInText verifies the behavior covered by parse input slash in text.
func TestParseInput_SlashInText(t *testing.T) {
	action, err := ParseInput("check /path/to/file")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	msg, ok := action.(*UserMessage)
	if !ok {
		t.Fatal("expected UserMessage for text starting with slash but not a command")
	}
	if msg.Text != "check /path/to/file" {
		t.Errorf("unexpected text: %q", msg.Text)
	}
}

// TestInputAction_Interface verifies the behavior covered by input action interface.
func TestInputAction_Interface(t *testing.T) {
	var _ InputAction = (*UserMessage)(nil)
	var _ InputAction = (*CompactCommand)(nil)
	var _ InputAction = (*SessionNewCommand)(nil)
	var _ InputAction = (*SessionListCommand)(nil)
	var _ InputAction = (*SessionCommand)(nil)
	var _ InputAction = (*HelpCommand)(nil)
	var _ InputAction = (*QuitCommand)(nil)
}

// TestFormatHelp verifies the behavior covered by format help.
func TestFormatHelp(t *testing.T) {
	help := FormatHelp()
	if help == "" {
		t.Error("help should not be empty")
	}
	expectedCommands := []string{"/compact", "/session new", "/session list", "/help", "/quit"}
	for _, cmd := range expectedCommands {
		if !contains(help, cmd) {
			t.Errorf("help should mention %q", cmd)
		}
	}
}

// contains implements the contains operation.
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

// containsHelper implements the contains helper operation.
func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
