// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

// contextWindowPercent implements the context window percent operation.
func contextWindowPercent(used, maxTokens uint32) uint32 {
	if maxTokens == 0 {
		return 0
	}
	calculated := (uint64(used) * 100) / uint64(maxTokens)
	if used > 0 && calculated == 0 {
		calculated = 1
	}
	if calculated > 100 {
		calculated = 100
	}
	return uint32(calculated)
}

// clampContextWindowUsed implements the clamp context window used operation.
func clampContextWindowUsed(used, maxTokens uint32) (uint32, bool) {
	if maxTokens > 0 && used > maxTokens {
		return maxTokens, true
	}
	return used, false
}

// formatContextWindowCompactUsage implements the format context window compact usage operation.
func formatContextWindowCompactUsage(used, maxTokens uint32) string {
	display, overLimit := clampContextWindowUsed(used, maxTokens)
	rendered := formatCompactCount(uint64(display))
	if overLimit {
		rendered += "+"
	}
	return rendered
}

// formatContextWindowNumberUsage implements the format context window number usage operation.
func formatContextWindowNumberUsage(used, maxTokens uint32) string {
	display, overLimit := clampContextWindowUsed(used, maxTokens)
	rendered := formatNumber(display)
	if overLimit {
		rendered += "+"
	}
	return rendered
}

// contextWindowAbovePercent implements the context window above percent operation.
func contextWindowAbovePercent(used, maxTokens, percent uint32) bool {
	if maxTokens == 0 {
		return false
	}
	return uint64(used)*100 > uint64(maxTokens)*uint64(percent)
}
