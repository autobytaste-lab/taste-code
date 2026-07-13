// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ToolBlockView renders tool-use and tool-result blocks with syntax-highlighted input/output, status indicators (running/success/error), and collapsible sections using Lip Gloss borders and padding.
package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

const previewLineCount = 5
const clawToolExpandEnv = "CLAW_TOOL_EXPAND"

// SessionExpandTools is a global flag controlling whether all tool bodies are shown.
var SessionExpandTools atomic.Bool

// init performs package initialization before normal execution starts.
func init() {
	SessionExpandTools.Store(false)
}

// BlockExpandRegistry tracks per-block expand state independently of the session-level toggle.
type BlockExpandRegistry struct {
	states map[uint64]bool // id -> expanded
}

// NewBlockExpandRegistry creates a new registry.
func NewBlockExpandRegistry() *BlockExpandRegistry {
	return &BlockExpandRegistry{states: make(map[uint64]bool)}
}

// IsExpanded returns true if globally forced or per-block set.
func (r *BlockExpandRegistry) IsExpanded(blockID uint64) bool {
	if r.states == nil {
		r.states = make(map[uint64]bool)
	}
	return r.states[blockID] || SessionExpandTools.Load()
}

// ToggleBlock toggles the expand state for a specific block. Returns the new value.
func (r *BlockExpandRegistry) ToggleBlock(blockID uint64) bool {
	if r.states == nil {
		r.states = make(map[uint64]bool)
	}
	next := !r.IsExpanded(blockID)
	r.states[blockID] = next
	return next
}

// SetBlock sets the expand state for a specific block.
func (r *BlockExpandRegistry) SetBlock(blockID uint64, expanded bool) {
	if r.states == nil {
		r.states = make(map[uint64]bool)
	}
	r.states[blockID] = expanded
}

// ClearAll clears all per-block states.
func (r *BlockExpandRegistry) ClearAll() {
	if r.states != nil {
		r.states = make(map[uint64]bool)
	}
}

// EnvForceExpandTools checks the CLAW_TOOL_EXPAND environment variable.
func EnvForceExpandTools() bool {
	v := os.Getenv(clawToolExpandEnv)
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
}

// SessionExpandToolsFlag returns the current session expand state.
func SessionExpandToolsFlag() bool {
	return SessionExpandTools.Load()
}

// SetSessionExpandTools sets the session expand state.
func SetSessionExpandTools(on bool) {
	SessionExpandTools.Store(on)
}

// ToggleSessionExpandTools toggles the global tool body expansion flag and returns the new value.
func ToggleSessionExpandTools() bool {
	next := !SessionExpandTools.Load()
	SessionExpandTools.Store(next)
	return next
}

// ToolsShowFullBody determines whether to render the entire tool body.
func ToolsShowFullBody(isToolError, commandExitOK bool) bool {
	return isToolError || !commandExitOK || EnvForceExpandTools() || SessionExpandTools.Load()
}

// TerminalFrameWidth returns the terminal width minus 2 for borders.
func TerminalFrameWidth() int {
	// Fallback to 78 (80 - 2) since we can't easily get terminal size in Go without crossterm
	return 78
}

const (
	grey         = "\x1b[38;5;245m"
	toolBullet   = "\x1b[38;5;208m⏺\x1b[0m"
	resultCorner = "⎿"
)

// SyntaxTokenForPath maps a file path extension to a syntax highlighting language token.
func SyntaxTokenForPath(path string) string {
	ext := filepath.Ext(path)
	if ext == "" {
		return "text"
	}
	ext = strings.ToLower(ext[1:]) // strip leading dot
	switch ext {
	case "rs":
		return "rust"
	case "toml":
		return "toml"
	case "md", "mdx":
		return "markdown"
	case "json":
		return "json"
	case "jsonc":
		return "jsonc"
	case "js", "cjs", "mjs":
		return "javascript"
	case "ts", "tsx":
		return "typescript"
	case "jsx":
		return "jsx"
	case "py", "pyi":
		return "python"
	case "go":
		return "go"
	case "c", "h":
		return "c"
	case "cc", "cpp", "cxx", "hpp", "hh":
		return "cpp"
	case "sh", "bash", "zsh":
		return "bash"
	case "yaml", "yml":
		return "yaml"
	case "html", "htm":
		return "html"
	case "css":
		return "css"
	case "scss":
		return "scss"
	case "sql":
		return "sql"
	case "xml":
		return "xml"
	case "swift":
		return "swift"
	case "kt", "kts":
		return "kotlin"
	case "java":
		return "java"
	case "rb":
		return "ruby"
	case "php":
		return "php"
	case "cs":
		return "cs"
	case "zig":
		return "zig"
	case "lua":
		return "lua"
	case "vim":
		return "vim"
	default:
		return "text"
	}
}

// RenderToolFrame renders a tool result block in the Claude Code style.
func RenderToolFrame(_toolName, statusRight string, metaLine *string, body string, totalLines int, expandBody bool) string {
	var out strings.Builder

	summary := buildSummary(metaLine, statusRight)
	out.WriteString(fmt.Sprintf("  %s%s%s  %s%s\n", dim, resultCorner, reset, summary, reset))

	showAll := expandBody || totalLines <= previewLineCount
	bodyLines := strings.Split(body, "\n")
	var visible []string
	if showAll {
		visible = bodyLines
	} else {
		limit := previewLineCount
		if len(bodyLines) < limit {
			limit = len(bodyLines)
		}
		visible = bodyLines[:limit]
	}

	frameWidth := TerminalFrameWidth() - 6 // indent + borders
	if frameWidth <= 0 {
		frameWidth = 10
	}

	for _, line := range visible {
		out.WriteString("     ")
		lineLen := utf8Runes(line)
		if lineLen > frameWidth {
			truncated := ""
			count := 0
			for _, ch := range line {
				if count >= frameWidth {
					break
				}
				truncated += string(ch)
				count++
			}
			out.WriteString(truncated)
			overflowChars := lineLen - frameWidth
			out.WriteString(fmt.Sprintf("%s… (+%d)%s", dim, overflowChars, reset))
		} else {
			out.WriteString(line)
		}
		out.WriteByte('\n')
	}

	if !showAll && totalLines > previewLineCount {
		hidden := totalLines - previewLineCount
		if hidden < 0 {
			hidden = 0
		}
		estChars := 0
		for i := previewLineCount; i < len(bodyLines); i++ {
			estChars += utf8Runes(bodyLines[i])
		}
		out.WriteString(fmt.Sprintf("%s     … %d lines hidden (~%d chars)%s\n", dim, hidden, estChars, reset))
	}

	return out.String()
}

// RenderDiffFrame renders a numbered-diff block for file edits using the existing DiffHunk type.
func RenderDiffFrame(summary string, hunks []DiffHunk, expandBody bool) string {
	var out strings.Builder
	out.WriteString(fmt.Sprintf("  %s%s%s  %s%s\n", dim, resultCorner, reset, summary, reset))

	allLines := make([]diffLine, 0)
	for _, hunk := range hunks {
		oldN := hunk.OldStart
		newN := hunk.NewStart
		for _, raw := range hunk.Lines {
			switch raw.Type {
			case "removed":
				allLines = append(allLines, diffLine{kind: '-', num: oldN, content: raw.Content})
				oldN++
			case "added":
				allLines = append(allLines, diffLine{kind: '+', num: newN, content: raw.Content})
				newN++
			default: // context
				allLines = append(allLines, diffLine{kind: ' ', num: oldN, content: raw.Content})
				oldN++
				newN++
			}
		}
	}

	total := len(allLines)
	showAll := expandBody || total <= previewLineCount*3
	var visible []diffLine
	if showAll {
		visible = allLines
	} else {
		limit := previewLineCount * 2
		if limit > total {
			limit = total
		}
		visible = allLines[:limit]
	}

	for _, dl := range visible {
		renderDiffLine(&out, &dl)
	}

	if !showAll && total > previewLineCount*2 {
		hidden := total - previewLineCount*2
		if hidden < 0 {
			hidden = 0
		}
		estChars := 0
		for i := previewLineCount * 2; i < len(allLines); i++ {
			estChars += utf8Runes(allLines[i].content)
		}
		out.WriteString(fmt.Sprintf("%s     … %d lines hidden (~%d chars)%s\n", dim, hidden, estChars, reset))
	}

	return out.String()
}

type diffLine struct {
	kind    rune // ' ', '-', '+'
	num     int
	content string
}

// renderDiffLine implements the render diff line operation.
func renderDiffLine(out *strings.Builder, dl *diffLine) {
	const redBg = "\x1b[48;2;60;0;0m"
	const greenBg = "\x1b[48;2;0;50;0m"
	const redFg = "\x1b[38;2;255;130;130m"
	const greenFg = "\x1b[38;2;130;255;130m"
	const eraseEol = "\x1b[K"

	numStr := fmt.Sprintf("%6d", dl.num)
	switch dl.kind {
	case '-':
		out.WriteString(fmt.Sprintf("%s%s%s%s%s -%s%s%s\n", redBg, dim, numStr, reset, redBg, redFg, dl.content, eraseEol+reset))
	case '+':
		out.WriteString(fmt.Sprintf("%s%s%s%s%s +%s%s%s\n", greenBg, dim, numStr, reset, greenBg, greenFg, dl.content, eraseEol+reset))
	default:
		out.WriteString(fmt.Sprintf("%s%s%s  %s%s%s\n", dim, numStr, reset, grey, dl.content, reset))
	}
}

// buildSummary implements the build summary operation.
func buildSummary(metaLine *string, statusRight string) string {
	meta := ""
	if metaLine != nil && *metaLine != "" {
		meta = *metaLine
	}
	status := strings.TrimSpace(statusRight)

	switch {
	case meta != "" && status == "":
		return meta
	case meta == "" && status != "":
		return status
	case meta != "" && status != "":
		return fmt.Sprintf("%s  %s", meta, status)
	default:
		return ""
	}
}

// FormatToolHeader formats a tool call header line: ⏺ ToolName(args).
func FormatToolHeader(displayName string, args string) string {
	if args == "" {
		return fmt.Sprintf("%s %s%s%s", toolBullet, "", displayName, reset)
	}
	return fmt.Sprintf("%s %s%s%s%s(%s)%s", toolBullet, "", displayName, reset, dim, args, reset)
}

// utf8Runes counts the number of UTF-8 runes in a string.
func utf8Runes(s string) int {
	return len([]rune(s))
}
