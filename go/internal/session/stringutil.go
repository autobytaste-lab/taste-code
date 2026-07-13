// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Internal string helpers for JSONL parsing: joinStrings, splitLines, trimSpace — thin wrappers around strings package used by the session loader.
package session

import (
	"strings"
)

// joinStrings implements the join strings operation.
func joinStrings(parts []string, sep string) string {
	return strings.Join(parts, sep)
}

// splitLines implements the split lines operation.
func splitLines(s string) []string {
	return strings.Split(s, "\n")
}

// trimSpace implements the trim space operation.
func trimSpace(s string) string {
	return strings.TrimSpace(s)
}
