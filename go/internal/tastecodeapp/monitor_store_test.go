// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"testing"

	monitorpkg "github.com/autobytaste-lab/tastecode-go/internal/monitor"
)

func TestFromMonitorRowsPreservesRequestCounts(t *testing.T) {
	rows := fromMonitorRows([]monitorpkg.TokenUsageTotal{
		{Provider: "anthropic", Model: "claude-test", InputTokens: 100, OutputTokens: 40, TotalTokens: 140, Requests: 3},
	})
	if len(rows) != 1 {
		t.Fatalf("rows = %+v, want one row", rows)
	}
	if rows[0].Requests != 3 {
		t.Fatalf("Requests = %d, want 3", rows[0].Requests)
	}
}

func TestFromMonitorRowsDefaultsMissingRequestCount(t *testing.T) {
	rows := fromMonitorRows([]monitorpkg.TokenUsageTotal{
		{Provider: "anthropic", Model: "claude-test", InputTokens: 100, OutputTokens: 40, TotalTokens: 140},
	})
	if len(rows) != 1 {
		t.Fatalf("rows = %+v, want one row", rows)
	}
	if rows[0].Requests != 1 {
		t.Fatalf("Requests = %d, want 1", rows[0].Requests)
	}
}
