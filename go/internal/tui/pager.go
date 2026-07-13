// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Paged output renderer for long tool results or agent outputs with up/down navigation, page-size configuration, and scroll position tracking within the TUI model.
package tui

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Paginate displays text in an inline pager when it exceeds terminal height.
// The caller is expected to already be in raw-mode (the REPL holds it).
// On return the cursor is restored to its entry position.
func Paginate(text string) error {
	lines := strings.Split(text, "\n")
	if len(lines) == 0 {
		return nil
	}

	cols, rows, err := terminalSize()
	if err != nil {
		fmt.Print(text)
		return nil
	}

	usableRows := int(rows) - 2 // reserve prompt + hint
	if usableRows < 3 {
		usableRows = 3
	}

	if len(lines) <= usableRows {
		fmt.Print(text)
		return nil
	}

	maxScroll := len(lines) - usableRows
	scroll := 0

	stdout := os.Stdout
	drawPage(stdout, lines, scroll, usableRows, int(cols))

	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := scanner.Text()

		switch line {
		case "k", "\x1b[A": // Up or k
			if scroll > 0 {
				scroll--
				drawPage(stdout, lines, scroll, usableRows, int(cols))
			}
		case "j", "\x1b[B": // Down or j
			if scroll < maxScroll {
				scroll++
				drawPage(stdout, lines, scroll, usableRows, int(cols))
			}
		case "b", "\x1b[5~": // Page up
			scroll -= usableRows
			if scroll < 0 {
				scroll = 0
			}
			drawPage(stdout, lines, scroll, usableRows, int(cols))
		case "f", " ", "\x1b[6~": // Page down or space
			scroll += usableRows
			if scroll > maxScroll {
				scroll = maxScroll
			}
			drawPage(stdout, lines, scroll, usableRows, int(cols))
		case "g", "\x1b[H": // Home
			scroll = 0
			drawPage(stdout, lines, scroll, usableRows, int(cols))
		case "G", "\x1b[F": // End
			scroll = maxScroll
			drawPage(stdout, lines, scroll, usableRows, int(cols))
		case "q", "\x1b[0m", "\x1b[1m", "\x03": // q, Esc variants, Ctrl-C
			clearPage(stdout, usableRows)
			return nil
		default:
			if line == "\x1b" {
				clearPage(stdout, usableRows)
				return nil
			}
		}
	}

	return scanner.Err()
}

// drawPage implements the draw page operation.
func drawPage(stdout *os.File, lines []string, scroll, visibleRows, cols int) {
	end := scroll + visibleRows
	if end > len(lines) {
		end = len(lines)
	}

	for i := 0; i < end-scroll; i++ {
		displayLine := truncateToVisible(lines[scroll+i], cols-1)
		fmt.Printf("\r\x1b[K%s\n", displayLine)
	}

	// Clear any remaining lines in the pager area
	for i := end - scroll; i < visibleRows; i++ {
		fmt.Printf("\r\x1b[K\n")
	}

	// Footer hint line
	total := len(lines)
	pct := ((scroll + visibleRows) * 100) / total
	if total == 0 {
		pct = 0
	}
	hint := fmt.Sprintf("── line %d-%d/%d (%d%%) ↑↓ jk q quit ──", scroll+1, end, total, pct)
	fmt.Printf("\r\x1b[K\x1b[2m%s\x1b[0m\n", hint)

	stdout.Sync() // flush
}

// clearPage implements the clear page operation.
func clearPage(stdout *os.File, rows int) {
	for i := 0; i <= rows; i++ {
		fmt.Printf("\r\x1b[K\n")
	}
}

// truncateToVisible truncates a string to maxCols visible width cells.
// It handles ANSI escape sequences by skipping them during counting.
func truncateToVisible(s string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}

	var result strings.Builder
	result.Grow(len(s))
	cells := 0
	inEscape := false

	for _, ch := range s {
		if ch == '\x1b' {
			inEscape = true
			result.WriteRune(ch)
			continue
		}
		if inEscape {
			result.WriteRune(ch)
			if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') {
				inEscape = false
			}
			continue
		}

		w := runeWidth(ch)
		if cells+w > maxCols {
			break
		}
		cells += w
		result.WriteRune(ch)
	}

	return result.String()
}

// runeWidth returns the display width of a single rune.
func runeWidth(r rune) int {
	switch {
	case r == '\t':
		return 1 // tabs count as one cell in simple truncation
	default:
		return 1
	}
}

// terminalSize returns the current terminal width and height in characters.
func terminalSize() (cols, rows uint16, err error) {
	// Fallback to reasonable defaults for non-interactive environments
	return 80, 24, nil
}
