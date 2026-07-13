// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package toolerrors

import (
	"regexp"
	"strings"
)

func normalizeToolName(value string) string {
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, "-", "_")
	return strings.ToLower(value)
}

// NormalizeError removes volatile identifiers, paths, timestamps, and numeric
// execution details so equivalent failures share a stable fingerprint.
func NormalizeError(errText, workspaceRoot, sessionID string) string {
	return normalizeError(errText, workspaceRoot, sessionID)
}

func normalizeError(errText, workspaceRoot, sessionID string) string {
	normalized := strings.TrimSpace(errText)
	if workspaceRoot != "" {
		normalized = strings.ReplaceAll(normalized, workspaceRoot, "<workspace>")
	}
	if sessionID != "" {
		normalized = strings.ReplaceAll(normalized, sessionID, "<session>")
	}
	normalized = isoTimestampPattern.ReplaceAllString(normalized, "<timestamp>")
	normalized = uuidPattern.ReplaceAllString(normalized, "<id>")
	normalized = longHexPattern.ReplaceAllString(normalized, "<id>")
	normalized = durationPattern.ReplaceAllString(normalized, "<duration>")
	normalized = exitStatusPattern.ReplaceAllString(normalized, "exit status <number>")
	normalized = linePattern.ReplaceAllString(normalized, "line <number>")
	normalized = columnPattern.ReplaceAllString(normalized, "column <number>")
	normalized = lineColumnPattern.ReplaceAllString(normalized, ":<number>:<number>")
	return strings.Join(strings.Fields(normalized), " ")
}

var (
	isoTimestampPattern = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}[T ][0-9:.]+(?:Z|[+-]\d{2}:?\d{2})?\b`)
	uuidPattern         = regexp.MustCompile(`\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`)
	longHexPattern      = regexp.MustCompile(`\b[0-9a-fA-F]{12,}\b`)
	durationPattern     = regexp.MustCompile(`\b\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h)(?:\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h))*\b`)
	exitStatusPattern   = regexp.MustCompile(`\bexit status \d+\b`)
	linePattern         = regexp.MustCompile(`\bline \d+\b`)
	columnPattern       = regexp.MustCompile(`\bcolumn \d+\b`)
	lineColumnPattern   = regexp.MustCompile(`:(\d+):(\d+)\b`)
)

func fingerprint(canonicalToolName, normalizedError string) string {
	return strings.TrimSpace(canonicalToolName) + ":" + strings.TrimSpace(normalizedError)
}

func categorizeError(errText string) string {
	lower := strings.ToLower(errText)
	switch {
	case strings.Contains(lower, "unknown tool"):
		return "unknown_tool"
	case strings.Contains(lower, "exit status"):
		return "command_exit"
	case strings.Contains(lower, "json"):
		return "json_parse"
	case strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline exceeded"):
		return "timeout"
	case strings.Contains(lower, "permission denied") || strings.Contains(lower, "no such file"):
		return "io"
	default:
		return ""
	}
}
