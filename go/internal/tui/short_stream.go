// ShortStream renderer for single-turn non-interactive prompts with streaming output — renders text deltas inline without full REPL frame overhead.
package tui

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ShortAssistantMessage represents a compact assistant message with tool summaries.
type ShortAssistantMessage struct {
	Text  string
	Tools []ShortToolSummary
}

// ShortToolSummary is a compact summary of a tool call.
type ShortToolSummary struct {
	DisplayName string // e.g., "Read", "Write", "Bash"
	Summary     string // human-readable like "src/main.rs" or "cargo test"
}

const (
	bulletColor = "\x1b[38;5;208m" // Orange ⏺
	dimStyle    = "\x1b[2m"
)

// RenderShortMessage renders a short assistant message line with bullet marker.
func RenderShortMessage(msg *ShortAssistantMessage) string {
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return ""
	}
	maxLen := 120
	runes := []rune(text)
	displayText := text
	if len(runes) > maxLen {
		displayText = string(runes[:maxLen]) + "…"
	}
	return fmt.Sprintf("%s⏺%s %s", bulletColor, reset, displayText)
}

// RenderShortTool renders a tool summary line (indented below assistant message).
func RenderShortTool(tool *ShortToolSummary) string {
	indent := "        " // 8 spaces to align under the bullet text
	body := tool.DisplayName
	if tool.Summary != "" {
		body += " " + tool.Summary
	}
	return fmt.Sprintf("%s%s%s (ctrl+o to expand)%s", indent, dimStyle, body, reset)
}

// RenderShortBlock renders a full short assistant block (message + tools).
func RenderShortBlock(msg *ShortAssistantMessage) string {
	var lines []string
	if strings.TrimSpace(msg.Text) != "" {
		lines = append(lines, RenderShortMessage(msg))
	}
	for _, tool := range msg.Tools {
		lines = append(lines, RenderShortTool(&tool))
	}
	return strings.Join(lines, "\n")
}

// BuildShortMessage creates a ShortAssistantMessage from text and optional tool info.
func BuildShortMessage(text string, toolName string, toolInput string) *ShortAssistantMessage {
	var tools []ShortToolSummary
	if toolName != "" && toolInput != "" {
		tools = append(tools, BuildShortToolSummary(toolName, toolInput))
	}

	displayText := text
	if text == "" {
		displayText = ""
	} else {
		for _, line := range strings.Split(text, "\n") {
			if strings.TrimSpace(line) != "" {
				displayText = strings.TrimSpace(line)
				break
			}
		}
	}

	return &ShortAssistantMessage{
		Text:  displayText,
		Tools: tools,
	}
}

// BuildShortToolSummary creates a ShortToolSummary from tool name and input.
func BuildShortToolSummary(name string, input string) ShortToolSummary {
	displayName := mapToolName(name)
	summary := parseToolSummary(name, input)

	return ShortToolSummary{
		DisplayName: displayName,
		Summary:     summary,
	}
}

// mapToolName maps tool names to display-friendly short names.
func mapToolName(name string) string {
	switch name {
	case "bash", "Bash", "run_shell_command":
		return "Bash"
	case "read_file", "Read":
		return "Read"
	case "write_file", "Write":
		return "Write"
	case "edit_file", "Edit":
		return "Update"
	case "glob_search", "Glob":
		return "Glob"
	case "grep_search", "Grep":
		return "Grep"
	case "web_search", "WebSearch":
		return "WebSearch"
	case "web_fetch", "fetch_url", "WebFetch":
		return "WebFetch"
	case "TodoWrite":
		return "Todos"
	default:
		return name
	}
}

// parseToolSummary extracts a human-readable summary from tool input JSON.
func parseToolSummary(name string, input string) string {
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(input), &parsed); err != nil {
		return ""
	}

	switch name {
	case "bash", "Bash", "run_shell_command":
		cmd, _ := parsed["command"].(string)
		if cmd == "" {
			return ""
		}
		return truncateForSummary(cmd, 100)
	case "read_file", "Read", "write_file", "Write", "edit_file", "Edit":
		return extractToolPath(parsed)
	case "glob_search", "Glob":
		pattern, _ := parsed["pattern"].(string)
		scope, _ := parsed["path"].(string)
		if pattern == "" {
			pattern = "?"
		}
		if scope == "" {
			scope = "."
		}
		return fmt.Sprintf("`%s` in %s", pattern, scope)
	case "grep_search", "Grep":
		pattern, _ := parsed["pattern"].(string)
		scope, _ := parsed["path"].(string)
		if pattern == "" {
			pattern = "?"
		}
		if scope == "" {
			scope = "."
		}
		return fmt.Sprintf("`%s` in %s", pattern, scope)
	case "web_search", "WebSearch":
		query, _ := parsed["query"].(string)
		return truncateForSummary(query, 100)
	default:
		return ""
	}
}

// extractToolPath extracts file path from tool input JSON.
func extractToolPath(parsed map[string]interface{}) string {
	for _, key := range []string{"file", "filePath", "path"} {
		if p, ok := parsed[key].(string); ok && p != "" {
			return p
		}
	}
	return "?"
}

// truncateForSummary truncates a string to the given character limit with ellipsis.
func truncateForSummary(value string, limit int) string {
	runes := []rune(value)
	if len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return value
}

// ShortAssistantStream manages cursor position and incremental output for short display mode.
type ShortAssistantStream struct {
	saved        bool
	renderedLines uint16
}

// NewShortAssistantStream creates a new short assistant stream renderer.
func NewShortAssistantStream() *ShortAssistantStream {
	return &ShortAssistantStream{}
}

// RenderBlock renders a complete short assistant block and returns the output string.
func (s *ShortAssistantStream) RenderBlock(msg *ShortAssistantMessage) string {
	block := RenderShortBlock(msg)
	if block == "" {
		return ""
	}

	s.saved = true
	s.renderedLines = visualLineCount(block, 80) // default terminal width
	return block
}

// Finalize commits the rendered block and clears state.
func (s *ShortAssistantStream) Finalize() {
	s.saved = false
	s.renderedLines = 0
}

// Clear any pending short stream output.
func (s *ShortAssistantStream) Clear() {
	s.saved = false
	s.renderedLines = 0
}

// IsActive returns whether the stream is currently active.
func (s *ShortAssistantStream) IsActive() bool {
	return s.saved
}

// visualLineCount counts how many rows a block string will occupy given terminal width.
func visualLineCount(block string, cols uint16) uint16 {
	if cols < 1 {
		cols = 80
	}
	colWidth := int(cols)
	var total uint16

	for _, line := range strings.Split(block, "\n") {
		w := ansiStrippedWidth(line)
		rows := uint16((w+colWidth-1)/colWidth) // ceiling division, but at least 1 for blank lines
		if rows < 1 {
			rows = 1
		}
		total += rows
	}

	return total
}

// ansiStrippedWidth returns the visual display width of a string with ANSI escapes stripped.
func ansiStrippedWidth(s string) int {
	width := 0
	runes := []rune(s)
	i := 0
	for i < len(runes) {
		ch := runes[i]
		if ch == '\x1b' && i+1 < len(runes) && runes[i+1] == '[' {
			// Skip CSI sequence: ESC [ ... final-byte (0x40–0x7E)
			i += 2
			for i < len(runes) {
				if runes[i] >= 0x40 && runes[i] <= 0x7e {
					break
				}
				i++
			}
			i++ // skip final byte
			continue
		}
		// Simple width: ASCII chars = 1, others = 1 (no full Unicode width support)
		width += 1
		i++
	}
	return width
}
