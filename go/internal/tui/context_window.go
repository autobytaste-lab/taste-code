package tui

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

func clampContextWindowUsed(used, maxTokens uint32) (uint32, bool) {
	if maxTokens > 0 && used > maxTokens {
		return maxTokens, true
	}
	return used, false
}

func formatContextWindowCompactUsage(used, maxTokens uint32) string {
	display, overLimit := clampContextWindowUsed(used, maxTokens)
	rendered := formatCompactCount(uint64(display))
	if overLimit {
		rendered += "+"
	}
	return rendered
}

func formatContextWindowNumberUsage(used, maxTokens uint32) string {
	display, overLimit := clampContextWindowUsed(used, maxTokens)
	rendered := formatNumber(display)
	if overLimit {
		rendered += "+"
	}
	return rendered
}

func contextWindowAbovePercent(used, maxTokens, percent uint32) bool {
	if maxTokens == 0 {
		return false
	}
	return uint64(used)*100 > uint64(maxTokens)*uint64(percent)
}
