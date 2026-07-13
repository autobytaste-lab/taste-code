// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Diff viewer for file edit previews within the TUI, rendering unified diff output with added/removed line highlighting using Lip Gloss styling.
package tui

import "strings"

// ANSI-colored unified git diff output.

const (
	dim      = "\x1b[2m"
	green    = "\x1b[38;5;70m"
	red      = "\x1b[38;5;203m"
	greenBg  = "\x1b[48;2;18;61;36m"
	redBg    = "\x1b[48;2;74;21;24m"
	cyanBold = "\x1b[1;36m"
)

var reset = "\x1b[0m"

// ColorizeGitDiff returns ANSI-colored git diff output.
func ColorizeGitDiff(text string) string {
	if text == "" {
		return ""
	}
	out := make([]byte, 0, len(text)+len(strings.Split(text, "\n"))*16)
	for _, line := range strings.Split(text, "\n") {
		styled := diffLineStyle(line)
		out = append(out, styled...)
		out = append(out, '\n')
	}
	if !strings.HasSuffix(text, "\n") {
		out = out[:len(out)-1] // drop extra newline for last line
	}
	return string(out)
}

// diffLineStyle implements the diff line style operation.
func diffLineStyle(line string) string {
	if strings.HasPrefix(line, "@@") || isDiffMetaPrefix(line) {
		return cyanBold + line + reset
	}
	if len(line) > 0 && line[0] == '+' {
		return greenBg + green + "+" + line[1:] + reset
	}
	if len(line) > 0 && line[0] == '-' {
		return redBg + red + "-" + line[1:] + reset
	}
	return dim + line + reset
}

// isDiffMetaPrefix implements the is diff meta prefix operation.
func isDiffMetaPrefix(line string) bool {
	prefixes := []string{
		"+++ ", "--- ", "diff --git ", "index ",
		"similarity index ", "Binary files ", "new file mode",
		"deleted file mode", "rename from", "rename to",
		"new mode", "old mode",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	return false
}
