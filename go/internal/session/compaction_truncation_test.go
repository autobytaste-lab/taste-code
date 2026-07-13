// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package session

import (
	"fmt"
	"strings"
	"testing"
)

func TestCompressCompactSummaryPreservesLedgerBeforeOrdinaryLines(t *testing.T) {
	var b strings.Builder
	b.WriteString("Conversation summary:\n")
	for i := 0; i < maxCompactSummaryLines+10; i++ {
		b.WriteString(fmt.Sprintf("- Ordinary line %02d that used to consume the fixed summary budget.\n", i))
	}
	b.WriteString("- Context ledger:\n")
	b.WriteString("  - Constraints:\n")
	b.WriteString("    - IMPORTANT: preserve OAuth token support even after compression.\n")
	b.WriteString("  - Todos:\n")
	b.WriteString("    - TODO next: patch go/internal/session/compaction.go.\n")
	b.WriteString("- Key timeline:\n")
	b.WriteString("  - user: filler timeline entry\n")

	compressed := compressCompactSummaryText(b.String())
	for _, want := range []string{
		"- Context ledger:",
		"  - Constraints:",
		"    - IMPORTANT: preserve OAuth token support",
		"  - Todos:",
		"    - TODO next: patch go/internal/session/compaction.go",
	} {
		if !strings.Contains(compressed, want) {
			t.Fatalf("compressed summary missing protected ledger line %q\nsummary:\n%s", want, compressed)
		}
	}
	if lines := strings.Split(compressed, "\n"); len(lines) > maxCompactSummaryLines {
		t.Fatalf("compressed summary has %d lines, want <= %d\nsummary:\n%s", len(lines), maxCompactSummaryLines, compressed)
	}
	ledgerLines := extractContextLedgerLines(compressed)
	if len(ledgerLines) == 0 {
		t.Fatalf("expected compressed ledger to remain parseable\nsummary:\n%s", compressed)
	}
}
