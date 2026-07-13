// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ParseInput: classifies raw user strings as slash-commands (compact, session new/list, help, quit/exit) vs regular messages. Defines SlashCommand enum for known commands.
package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// SlashCommand represents a recognized slash command.
type SlashCommand int

const (
	SlashUnknown SlashCommand = iota
	SlashCompact
	SlashSessionNew
	SlashSessionList
	SlashHelp
	SlashQuit
	SlashExit
)

// ParseInput processes user input and returns the appropriate action.
func ParseInput(input string) (action InputAction, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, fmt.Errorf("empty input")
	}

	// Check for slash commands
	if strings.HasPrefix(input, "/") {
		parts := strings.Fields(input)
		cmd := strings.ToLower(parts[0][1:]) // Remove leading "/"

		switch cmd {
		case "compact":
			return &CompactCommand{}, nil
		case "session", "s":
			if len(parts) > 1 {
				subCmd := strings.ToLower(parts[1])
				switch subCmd {
				case "new", "n":
					return &SessionNewCommand{}, nil
				case "list", "l":
					return &SessionListCommand{}, nil
				}
			}
			if len(parts) == 1 || strings.TrimSpace(parts[1]) == "" {
				// No subcommand — show current session
				return &SessionCommand{Action: "show"}, nil
			}
			// Unknown session subcommand — return nil action
			return nil, nil
		case "help", "h", "?":
			return &HelpCommand{}, nil
		case "quit", "q", "exit", "e":
			return &QuitCommand{}, nil
		default:
			return nil, fmt.Errorf("unknown command: %s (type /help for available commands)", cmd)
		}
	}

	// Regular user message
	return &UserMessage{Text: input}, nil
}

// InputAction is the interface implemented by all parsed inputs.
type InputAction interface {
	isInputAction()
}

// UserMessage represents a regular text input from the user.
type UserMessage struct {
	Text string
}

// UserMessage.isInputAction implements the is input action operation for the UserMessage receiver.
func (*UserMessage) isInputAction() {}

// CompactCommand triggers session compaction.
type CompactCommand struct{}

// CompactCommand.isInputAction implements the is input action operation for the CompactCommand
// receiver.
func (*CompactCommand) isInputAction() {}

// SessionNewCommand creates a new session.
type SessionNewCommand struct{}

// SessionNewCommand.isInputAction implements the is input action operation for the
// SessionNewCommand receiver.
func (*SessionNewCommand) isInputAction() {}

// SessionListCommand lists available sessions.
type SessionListCommand struct{}

// SessionListCommand.isInputAction implements the is input action operation for the
// SessionListCommand receiver.
func (*SessionListCommand) isInputAction() {}

// SessionCommand handles general session operations.
type SessionCommand struct {
	Action string // "show", "new", "list"
}

// SessionCommand.isInputAction implements the is input action operation for the SessionCommand
// receiver.
func (*SessionCommand) isInputAction() {}

// HelpCommand shows help information.
type HelpCommand struct{}

// HelpCommand.isInputAction implements the is input action operation for the HelpCommand receiver.
func (*HelpCommand) isInputAction() {}

// QuitCommand exits the application.
type QuitCommand struct{}

// QuitCommand.isInputAction implements the is input action operation for the QuitCommand receiver.
func (*QuitCommand) isInputAction() {}

// ReadInteractiveLine reads a single line from stdin interactively.
func ReadInteractiveLine(prompt string) (string, error) {
	if prompt != "" {
		fmt.Print(prompt)
	}

	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("read input: %w", err)
	}

	return strings.TrimSpace(line), nil
}

// ReadMultiLineInput reads multi-line input terminated by a backslash on its own line.
func ReadMultiLineInput(prompt string) (string, error) {
	if prompt != "" {
		fmt.Print(prompt)
	}

	var lines []string
	reader := bufio.NewReader(os.Stdin)

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return strings.Join(lines, "\n"), fmt.Errorf("read input: %w", err)
		}

		trimmed := strings.TrimSpace(line)
		if trimmed == `\\` {
			break
		}
		lines = append(lines, line)
	}

	return strings.Join(lines, ""), nil
}

// FormatHelp returns a formatted help string.
func FormatHelp() string {
	return `Available commands:
  /compact          Compact the current session to reduce token usage
  /session new      Start a new conversation session
  /session list     List available sessions
  /help             Show this help message
  /quit, /exit      Exit the application

To enter multi-line input, end with a backslash (\) on its own line.`
}
