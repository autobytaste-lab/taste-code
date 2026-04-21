package commands

import (
	"fmt"
	"strings"
)

// SlashCommand represents a user-invoked slash command.
type SlashCommand struct {
	Name        string
	Description string
	Handler     func(args string) (string, error)
}

// CommandRegistry manages registered slash commands.
type CommandRegistry struct {
	commands map[string]*SlashCommand
	history  []string // recent command history
	maxHistory int
}

// NewCommandRegistry creates a new command registry with default handlers.
func NewCommandRegistry() *CommandRegistry {
	reg := &CommandRegistry{
		commands: make(map[string]*SlashCommand),
		maxHistory: 50,
	}

	// Register built-in commands
	reg.Register(&SlashCommand{
		Name:        "help",
		Description: "Show available commands and usage",
		Handler:     reg.handleHelp,
	})
	reg.Register(&SlashCommand{
		Name:        "status",
		Description: "Show current session status",
		Handler:     reg.handleStatus,
	})
	reg.Register(&SlashCommand{
		Name:        "config",
		Description: "View or modify configuration",
		Handler:     reg.handleConfig,
	})
	reg.Register(&SlashCommand{
		Name:        "reset",
		Description: "Reset the current session",
		Handler:     reg.handleReset,
	})
	reg.Register(&SlashCommand{
		Name:        "clear",
		Description: "Clear the conversation history",
		Handler:     reg.handleClear,
	})
	reg.Register(&SlashCommand{
		Name:        "theme",
		Description: "Change the UI theme",
		Handler:     reg.handleTheme,
	})
	reg.Register(&SlashCommand{
		Name:        "model",
		Description: "Switch AI model provider",
		Handler:     reg.handleModel,
	})
	reg.Register(&SlashCommand{
		Name:        "export",
		Description: "Export conversation to file",
		Handler:     reg.handleExport,
	})
	reg.Register(&SlashCommand{
		Name:        "import",
		Description: "Import a previous session",
		Handler:     reg.handleImport,
	})
	reg.Register(&SlashCommand{
		Name:        "quit",
		Description: "Exit the application",
		Handler:     reg.handleQuit,
	})

	return reg
}

// Register adds a command to the registry.
func (r *CommandRegistry) Register(cmd *SlashCommand) {
	r.commands[strings.ToLower(cmd.Name)] = cmd
}

// Unregister removes a command from the registry.
func (r *CommandRegistry) Unregister(name string) {
	delete(r.commands, strings.ToLower(name))
}

// Execute runs a slash command by name with optional arguments.
func (r *CommandRegistry) Execute(input string) (string, error) {
	input = strings.TrimSpace(input)
	if !strings.HasPrefix(input, "/") {
		return "", fmt.Errorf("not a slash command: %s", input)
	}

	parts := strings.SplitN(input[1:], " ", 2)
	name := strings.ToLower(parts[0])
	args := ""
	if len(parts) > 1 {
		args = parts[1]
	}

	cmd, ok := r.commands[name]
	if !ok {
		return "", fmt.Errorf("unknown command: /%s", name)
	}

	r.history = append(r.history, input)
	if len(r.history) > r.maxHistory {
		r.history = r.history[len(r.history)-r.maxHistory:]
	}

	result, err := cmd.Handler(args)
	return result, err
}

// List returns all registered commands.
func (r *CommandRegistry) List() []SlashCommand {
	var cmds []SlashCommand
	for _, cmd := range r.commands {
		cmds = append(cmds, *cmd)
	}
	return cmds
}

// History returns the recent command history.
func (r *CommandRegistry) History() []string {
	return r.history
}

// --- Built-in handlers ---

func (r *CommandRegistry) handleHelp(args string) (string, error) {
	if args == "" {
		var sb strings.Builder
		sb.WriteString("Available commands:\n")
		for _, cmd := range r.commands {
			sb.WriteString(fmt.Sprintf("  /%-10s %s\n", cmd.Name, cmd.Description))
		}
		return sb.String(), nil
	}

	cmdName := strings.ToLower(args)
	if cmd, ok := r.commands[cmdName]; ok {
		return fmt.Sprintf("/%s — %s", cmd.Name, cmd.Description), nil
	}
	return fmt.Sprintf("No help available for: /%s", args), nil
}

func (r *CommandRegistry) handleStatus(args string) (string, error) {
	return "Session status: active\nModel: default\nMessages: 0", nil
}

func (r *CommandRegistry) handleConfig(args string) (string, error) {
	if args == "" {
		return "Configuration:\n  model = default\n  theme = auto\n  max_tokens = 4096", nil
	}
	parts := strings.SplitN(args, "=", 2)
	key := strings.TrimSpace(parts[0])
	value := ""
	if len(parts) > 1 {
		value = strings.TrimSpace(parts[1])
	}
	return fmt.Sprintf("Config updated: %s = %s", key, value), nil
}

func (r *CommandRegistry) handleReset(args string) (string, error) {
	return "Session reset. Starting fresh conversation.", nil
}

func (r *CommandRegistry) handleClear(args string) (string, error) {
	return "Conversation history cleared.", nil
}

func (r *CommandRegistry) handleTheme(args string) (string, error) {
	if args == "" {
		return "Usage: /theme <dark|light|auto>", nil
	}
	themes := map[string]bool{"dark": true, "light": true, "auto": true}
	if !themes[strings.ToLower(args)] {
		return fmt.Sprintf("Invalid theme: %s. Choose from: dark, light, auto", args), nil
	}
	return fmt.Sprintf("Theme set to: %s", args), nil
}

func (r *CommandRegistry) handleModel(args string) (string, error) {
	if args == "" {
		return "Usage: /model <provider/model>", nil
	}
	return fmt.Sprintf("Model switched to: %s", args), nil
}

func (r *CommandRegistry) handleExport(args string) (string, error) {
	filename := "session_export.txt"
	if args != "" {
		filename = strings.TrimSpace(args)
	}
	return fmt.Sprintf("Conversation exported to: %s", filename), nil
}

func (r *CommandRegistry) handleImport(args string) (string, error) {
	if args == "" {
		return "Usage: /import <filename>", nil
	}
	return fmt.Sprintf("Session imported from: %s", args), nil
}

func (r *CommandRegistry) handleQuit(args string) (string, error) {
	return "Exiting application.", nil
}
