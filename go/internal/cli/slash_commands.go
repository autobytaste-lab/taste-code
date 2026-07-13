// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// SlashHandler / CommandRegistry: legacy inline slash-command handlers for the REPL. Provides regex-pattern matching and handler dispatch for recognized commands.
package cli

import (
	"fmt"
	"strings"
)

// SlashHandler represents a slash command handler.
type SlashHandler struct {
	Name        string
	Description string
	Pattern     string // regex pattern to match
	Handler     func(args string) string
}

// CommandRegistry manages registered slash commands.
type CommandRegistry struct {
	commands map[string]*SlashHandler
}

// NewCommandRegistry creates a new command registry.
func NewCommandRegistry() *CommandRegistry {
	return &CommandRegistry{
		commands: make(map[string]*SlashHandler),
	}
}

// Register adds a slash command to the registry.
func (cr *CommandRegistry) Register(cmd *SlashHandler) {
	cr.commands[strings.ToLower(cmd.Name)] = cmd
}

// Handle processes a slash command input and returns the result.
func (cr *CommandRegistry) Handle(input string) (string, bool) {
	input = strings.TrimSpace(input)
	if !strings.HasPrefix(input, "/") {
		return "", false
	}

	parts := strings.SplitN(input[1:], " ", 2)
	name := strings.ToLower(parts[0])
	args := ""
	if len(parts) > 1 {
		args = parts[1]
	}

	cmd, ok := cr.commands[name]
	if !ok {
		return fmt.Sprintf("Unknown command: /%s. Type /help for available commands.", name), true
	}

	return cmd.Handler(args), true
}

// Help returns a formatted help string for all registered commands.
func (cr *CommandRegistry) Help() string {
	var sb strings.Builder
	sb.WriteString("=== Available Commands ===\n\n")

	for _, cmd := range cr.commands {
		sb.WriteString(fmt.Sprintf("/%s — %s\n", cmd.Name, cmd.Description))
	}

	return sb.String()
}

// Built-in commands.

func registerBuiltinCommands(reg *CommandRegistry) {
	reg.Register(&SlashHandler{
		Name:        "help",
		Description: "Show available commands",
		Pattern:     `^/help$`,
		Handler: func(args string) string {
			return reg.Help()
		},
	})

	reg.Register(&SlashHandler{
		Name:        "status",
		Description: "Show current session status",
		Pattern:     `^/status$`,
		Handler: func(args string) string {
			return "Session status: active\nModel: claude-sonnet-4-20250514\nTokens used: 0/128000"
		},
	})

	reg.Register(&SlashHandler{
		Name:        "clear",
		Description: "Clear the current conversation",
		Pattern:     `^/clear$`,
		Handler: func(args string) string {
			return "Conversation cleared."
		},
	})

	reg.Register(&SlashHandler{
		Name:        "model",
		Description: "Switch LLM model",
		Pattern:     `^/model\s+\S+`,
		Handler: func(args string) string {
			if args == "" {
				return "Usage: /model <model-name>"
			}
			return fmt.Sprintf("Switched to model: %s", strings.TrimSpace(args))
		},
	})

	reg.Register(&SlashHandler{
		Name:        "compact",
		Description: "Manually trigger session compaction",
		Pattern:     `^/compact$`,
		Handler: func(args string) string {
			return "Session compaction triggered."
		},
	})

	reg.Register(&SlashHandler{
		Name:        "lane",
		Description: "Manage Git lanes",
		Pattern:     `^/lane\s+\S+`,
		Handler: func(args string) string {
			parts := strings.Fields(args)
			if len(parts) == 0 {
				return "Usage: /lane <create|list|switch> [name]"
			}
			action := parts[0]
			switch action {
			case "create":
				name := ""
				if len(parts) > 1 {
					name = parts[1]
				}
				return fmt.Sprintf("Lane created: %s", name)
			case "list":
				return "Active lanes:\n- main\n- claude/runtime/fix-compaction"
			case "switch":
				if len(parts) < 2 {
					return "Usage: /lane switch <name>"
				}
				return fmt.Sprintf("Switched to lane: %s", parts[1])
			default:
				return fmt.Sprintf("Unknown lane action: %s", action)
			}
		},
	})

	reg.Register(&SlashHandler{
		Name:        "config",
		Description: "View or set configuration",
		Pattern:     `^/config\s+\S+`,
		Handler: func(args string) string {
			parts := strings.Fields(args)
			if len(parts) == 0 {
				return "Usage: /config <key> [value]"
			}
			key := parts[0]
			if len(parts) > 1 {
				return fmt.Sprintf("Set %s = %s", key, parts[1])
			}
			return fmt.Sprintf("%s = (current value)", key)
		},
	})

	reg.Register(&SlashHandler{
		Name:        "tools",
		Description: "List available tools",
		Pattern:     `^/tools$`,
		Handler: func(args string) string {
			return "Available tools:\n- bash\n- read_file\n- write_file\n- edit_file\n- glob_search\n- grep_search\n- WebFetch\n- WebSearch"
		},
	})

	reg.Register(&SlashHandler{
		Name:        "quit",
		Description: "Exit the application",
		Pattern:     `^/quit$`,
		Handler: func(args string) string {
			return "Exiting..."
		},
	})
}
