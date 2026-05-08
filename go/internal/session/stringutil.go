// Internal string helpers for JSONL parsing: joinStrings, splitLines, trimSpace — thin wrappers around strings package used by the session loader.
package session

import (
	"strings"
)

func joinStrings(parts []string, sep string) string {
	return strings.Join(parts, sep)
}

func splitLines(s string) []string {
	return strings.Split(s, "\n")
}

func trimSpace(s string) string {
	return strings.TrimSpace(s)
}
