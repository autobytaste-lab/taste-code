// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"strings"
	"testing"
)

func TestRuntimeMergeCompactSummariesCapsAndFlattensNestedHistory(t *testing.T) {
	existing := "<summary>\nConversation summary:\n- Previously compacted context:\n  - Scope: 100 earlier messages compacted.\n  - Key files referenced: /tmp/a.go, /tmp/b.go.\n- Newly compacted context:\n  - Current work: continue fixing token growth.\n- Key timeline:\n  - user: old request\n</summary>"
	var newBuilder strings.Builder
	newBuilder.WriteString("<summary>\nConversation summary:\n")
	for i := 0; i < 40; i++ {
		newBuilder.WriteString("- Key files referenced: /very/long/path/file")
		newBuilder.WriteString(string(rune('a' + rune(i%26))))
		newBuilder.WriteString(".go, /another/long/path/file.go.\n")
	}
	newBuilder.WriteString("- Key timeline:\n")
	for i := 0; i < 20; i++ {
		newBuilder.WriteString("  - assistant: repeated implementation detail that should not all survive.\n")
	}
	newBuilder.WriteString("</summary>")

	merged := mergeCompactSummaries(existing, newBuilder.String())
	if len([]rune(merged)) > defaultMaxChars+len("<summary>\n\n</summary>") {
		t.Fatalf("merged summary too large: %d chars\n%s", len([]rune(merged)), merged)
	}
	if strings.Count(merged, "Previously compacted context") > 1 || strings.Count(merged, "Newly compacted context") > 1 {
		t.Fatalf("merged summary should not nest previous/new sections:\n%s", merged)
	}
	if strings.Contains(merged, "  - - Previously compacted context") || strings.Contains(merged, "  - - Newly compacted context") {
		t.Fatalf("merged summary contains nested section bullets:\n%s", merged)
	}
	if !strings.Contains(merged, "additional summary line(s) omitted") {
		t.Fatalf("merged summary should report omitted summary lines:\n%s", merged)
	}
}
