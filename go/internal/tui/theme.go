package tui

import "fmt"

// Theme defines color/style settings for the TUI.
type Theme struct {
	UserColor       string // ANSI color code for user messages
	AssistantColor  string // ANSI color code for assistant messages
	SystemColor     string // ANSI color code for system messages
	PromptColor     string // ANSI color code for input prompt
	StatusColor     string // ANSI color code for status bar
	ErrorColor      string // ANSI color code for errors
	SuccessColor    string // ANSI color code for success indicators
	WarningColor    string // ANSI color code for warnings
}

// DefaultTheme returns the default light theme.
func DefaultTheme() Theme {
	return Theme{
		UserColor:       "\033[36m",   // Cyan
		AssistantColor:  "\033[32m",   // Green
		SystemColor:     "\033[90m",   // Gray
		PromptColor:     "\033[1;34m", // Bold blue
		StatusColor:     "\033[90m",   // Gray
		ErrorColor:      "\033[31m",   // Red
		SuccessColor:    "\033[32m",   // Green
		WarningColor:    "\033[33m",   // Yellow
	}
}

// DarkTheme returns a dark mode theme.
func DarkTheme() Theme {
	return Theme{
		UserColor:       "\033[96m",   // Light cyan
		AssistantColor:  "\033[92m",   // Light green
		SystemColor:     "\033[97m",   // White
		PromptColor:     "\033[1;94m", // Bold light blue
		StatusColor:     "\033[97m",   // White
		ErrorColor:      "\033[91m",   // Light red
		SuccessColor:    "\033[92m",   // Light green
		WarningColor:    "\033[93m",   // Light yellow
	}
}

// Reset resets all ANSI color codes.
const Reset = "\033[0m"

// Color wraps text in the given ANSI color code.
func Color(text, color string) string {
	if color == "" || !supportsColor() {
		return text
	}
	return fmt.Sprintf("%s%s%s", color, text, Reset)
}

// supportsColor checks if the terminal supports ANSI colors.
func supportsColor() bool {
	// In a real implementation, this would check TERM and other env vars.
	// For now, assume colors are always supported.
	return true
}
