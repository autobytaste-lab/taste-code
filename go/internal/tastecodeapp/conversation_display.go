// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import "strings"

func normalizeProviderConversationDisplay(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	normalized = strings.ReplaceAll(normalized, "_", "-")
	switch normalized {
	case "":
		return ""
	case "vllm", "vllm-mlx":
		return "codex"
	case "codex", "openai":
		return "codex"
	case "lmstudio", "lm-studio", "local":
		return "lmstudio"
	case "auto":
		return "auto"
	default:
		return strings.TrimSpace(value)
	}
}
