// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"strings"
	"testing"
)

func TestRuntimeMergeCompactSummariesCapsAndFlattensNestedHistory(t *testing.T) {
	existing := "<summary>
Conversation summary:
- Previously compacted context:
  - Scope: 100 earlier messages compacted.
  - Key files referenced: /tmp/a.go, /tmp/b.go.
- Newly compacted context:
  - Current work: continue fixing token growth.
- Key timeline:
  - user: old request
</summary>"
	var newBuilder strings.Builder
	newBuilder.WriteString("<summary>
Conversation summary:
")
	for i := 0; i < 40; i++ {
		newBuilder.WriteString("- Key files referenced: /very/long/path/file")
		newBuilder.WriteString(string(rune('a' + rune(i%26))))
		newBuilder.WriteString(".go, /another/long/path/file.go.
")
	}
	newBuilder.WriteString("- Key timeline:
")
	for i := 0; i < 20; i++ {
		newBuilder.WriteString("  - assistant: repeated implementation detail that should not all survive.
")
	}
	newBuilder.WriteString("</summary>")

	merged := mergeCompactSummaries(existing, newBuilder.String())
	if len([]rune(merged)) > defaultMaxChars+len("<summary>

</summary>") {
		t.Fatalf("merged summary too large: %d chars
%s", len([]rune(merged)), merged)
	}
	if strings.Count(merged, "Previously compacted context") > 1 || strings.Count(merged, "Newly compacted context") > 1 {
		t.Fatalf("merged summary should not nest previous/new sections:
%s", merged)
	}
	if strings.Contains(merged, "  - - Previously compacted context") || strings.Contains(merged, "  - - Newly compacted context") {
		t.Fatalf("merged summary contains nested section bullets:
%s", merged)
	}
	if !strings.Contains(merged, "additional summary line(s) omitted") {
		t.Fatalf("merged summary should report omitted summary lines:
%s", merged)
	}
}
