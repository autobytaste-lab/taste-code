// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import "testing"

// TestRuntimeMonitorCountersTrackActiveWork verifies the behavior covered by runtime monitor
// counters track active work.
func TestRuntimeMonitorCountersTrackActiveWork(t *testing.T) {
	before := RuntimeMonitorCounters()

	recordRuntimeTurnStarted()
	recordRuntimeToolStarted()
	recordRuntimeToolStarted()
	current := RuntimeMonitorCounters()
	if current.ActiveTurns != before.ActiveTurns+1 {
		t.Fatalf("active turns = %d, want %d", current.ActiveTurns, before.ActiveTurns+1)
	}
	if current.ActiveTools != before.ActiveTools+2 {
		t.Fatalf("active tools = %d, want %d", current.ActiveTools, before.ActiveTools+2)
	}

	recordRuntimeToolFinished()
	recordRuntimeToolFinished()
	recordRuntimeTurnFinished()
	after := RuntimeMonitorCounters()
	if after != before {
		t.Fatalf("counters after cleanup = %+v, want %+v", after, before)
	}
}
