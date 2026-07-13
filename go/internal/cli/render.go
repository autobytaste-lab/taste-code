// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Renderer: formats assistant events (text deltas, tool use, tool results) with optional ANSI color support. Streams text in green and tool blocks in dimmed style.
package cli

import (
	"fmt"
	"os"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// Renderer handles formatted output of conversation events.
type Renderer struct {
	useColor bool
}

// NewRenderer creates a new renderer with optional color support.
func NewRenderer(useColor bool) *Renderer {
	return &Renderer{useColor: useColor}
}

// RenderEvent renders a single assistant event to stdout.
func (r *Renderer) RenderEvent(event types.AssistantEvent) {
	switch event.Type {
	case types.EventTextDelta:
		fmt.Print(colorize(event.TextDelta, colorGreen))
	case types.EventToolUse:
		r.renderToolUse(event.ToolName, event.ToolUseID, event.ToolInput)
	case types.EventUsage:
		if event.Usage != nil {
			fmt.Fprintf(os.Stderr, "
[usage] input=%d output=%d total=%d
",
				event.Usage.InputTokens, event.Usage.OutputTokens, event.Usage.TotalTokens)
		}
	case types.EventMessageStop:
		fmt.Println() // newline after streaming ends
	}
}

// RenderToolUse renders a tool use block with name and input.
func (r *Renderer) renderToolUse(name, id, input string) {
	if r.useColor {
		fmt.Fprintf(os.Stderr, "
%s
", colorize(fmt.Sprintf("🔧 Tool: %s (%s)", name, id), colorCyan))
	} else {
		fmt.Fprintf(os.Stderr, "
[tool] %s (%s)
", name, id)
	}

	if input != "" && len(input) < 500 {
		fmt.Fprintf(os.Stderr, "    %s
", truncateString(input, 480))
	} else if input != "" {
		fmt.Fprintf(os.Stderr, "    [input truncated, length: %d]
", len(input))
	}
}

// RenderTurnSummary renders a turn summary after completion.
func (r *Renderer) RenderTurnSummary(summary *types.TurnSummary) {
	if r.useColor {
		fmt.Fprintf(os.Stderr, "
%s
", colorize("✓ Turn complete", colorGreen))
	} else {
		fmt.Fprintln(os.Stderr, "
[turn] complete")
	}

	if summary.Usage.TotalTokens > 0 {
		fmt.Fprintf(os.Stderr, "    tokens: input=%d output=%d total=%d
",
			summary.Usage.InputTokens, summary.Usage.OutputTokens, summary.Usage.TotalTokens)
	}

	if summary.Iterations > 0 {
		fmt.Fprintf(os.Stderr, "    iterations: %d
", summary.Iterations)
	}

	if len(summary.ToolResults) > 0 {
		fmt.Fprintf(os.Stderr, "    tool results: %d
", len(summary.ToolResults))
		for i, tr := range summary.ToolResults {
			content := truncateString(tr.TextContent(), 80)
			fmt.Fprintf(os.Stderr, "      [%d] %s
", i+1, content)
		}
	}

	if len(summary.AssistantMessages) > 0 {
		fmt.Fprintf(os.Stderr, "    assistant messages: %d
", len(summary.AssistantMessages))
	}
}

// RenderError renders an error message with context.
func (r *Renderer) RenderError(err error, context string) {
	msg := err.Error()
	if context != "" {
		msg = fmt.Sprintf("%s: %s", context, msg)
	}

	if r.useColor {
		fmt.Fprintf(os.Stderr, "%s
", colorize("✗ Error", colorRed))
		fmt.Fprintf(os.Stderr, "    %s
", colorize(msg, colorRed))
	} else {
		fmt.Fprintf(os.Stderr, "
[error] %s: %s
", context, msg)
	}
}

// RenderProgress renders a bootstrap progress message.
func (r *Renderer) RenderProgress(phase string, status string) {
	prefix := "  ◌"
	if r.useColor {
		fmt.Fprintf(os.Stderr, "%s %s: %s
", prefix, colorize(phase, colorYellow), status)
	} else {
		fmt.Fprintf(os.Stderr, "
%s %s: %s
", prefix, phase, status)
	}
}

// RenderConnected renders a connection confirmation.
func (r *Renderer) RenderConnected(provider, model string) {
	if r.useColor {
		fmt.Fprintf(os.Stdout, "%s (%s)
", colorize("Connected", colorGreen), model)
		fmt.Fprintf(os.Stderr, "    provider: %s
", provider)
	} else {
		fmt.Fprintln(os.Stdout, "Connected to "+model+" ("+provider+")")
	}
}

// RenderSessionInfo renders session information.
func (r *Renderer) RenderSessionInfo(sessionID string, messageCount int) {
	if r.useColor {
		fmt.Fprintf(os.Stdout, "%s (%d messages)
", colorize("Session", colorCyan), messageCount)
		fmt.Fprintf(os.Stderr, "    id: %s
", sessionID)
	} else {
		fmt.Fprintf(os.Stdout, "Session: %s (%d messages)
", sessionID, messageCount)
	}
}

// RenderCompaction renders compaction result.
func (r *Renderer) RenderCompaction(summary string, removed int) {
	if r.useColor {
		fmt.Fprintf(os.Stderr, "%s
", colorize("✓ Session compacted", colorGreen))
		fmt.Fprintf(os.Stderr, "    summary: %s
", truncateString(summary, 120))
		fmt.Fprintf(os.Stderr, "    removed: %d messages
", removed)
	} else {
		fmt.Fprintln(os.Stderr, "
[compact] session compacted")
		fmt.Fprintf(os.Stderr, "    removed: %d messages
", removed)
	}
}

// RenderSlashCommand renders the result of a slash command.
func (r *Renderer) RenderSlashCommand(action InputAction) {
	switch action.(type) {
	case *HelpCommand:
		fmt.Println(FormatHelp())
	case *QuitCommand, *ExitCommand:
		if r.useColor {
			fmt.Fprintf(os.Stderr, "%s
", colorize("Goodbye!", colorYellow))
		} else {
			fmt.Fprintln(os.Stderr, "
Bye!")
		}
	default:
		fmt.Fprintf(os.Stderr, "[command] %T executed
", action)
	}
}

// --- Color helpers ---

const (
	colorReset  = "\033[0m"
	colorGreen  = "\033[32m"
	colorRed    = "\033[31m"
	colorYellow = "\033[33m"
	colorCyan   = "\033[36m"
)

// colorize implements the colorize operation.
func colorize(text string, color string) string {
	return color + text + colorReset
}

// truncateString implements the truncate string operation.
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// Ensure ExitCommand exists (referenced in RenderSlashCommand).
type ExitCommand struct{}

// ExitCommand.isInputAction implements the is input action operation for the ExitCommand receiver.
func (*ExitCommand) isInputAction() {}
