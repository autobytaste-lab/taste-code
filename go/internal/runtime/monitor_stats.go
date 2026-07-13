// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import "sync/atomic"

type MonitorCounters struct {
	ActiveTurns int
	ActiveTools int
}

var runtimeMonitorCounters struct {
	activeTurns atomic.Int64
	activeTools atomic.Int64
}

// RuntimeMonitorCounters runs time monitor counters.
func RuntimeMonitorCounters() MonitorCounters {
	return MonitorCounters{
		ActiveTurns: int(maxInt64(0, runtimeMonitorCounters.activeTurns.Load())),
		ActiveTools: int(maxInt64(0, runtimeMonitorCounters.activeTools.Load())),
	}
}

// recordRuntimeTurnStarted implements the record runtime turn started operation.
func recordRuntimeTurnStarted() {
	runtimeMonitorCounters.activeTurns.Add(1)
}

// recordRuntimeTurnFinished implements the record runtime turn finished operation.
func recordRuntimeTurnFinished() {
	runtimeMonitorCounters.activeTurns.Add(-1)
}

// recordRuntimeToolStarted implements the record runtime tool started operation.
func recordRuntimeToolStarted() {
	runtimeMonitorCounters.activeTools.Add(1)
}

// recordRuntimeToolFinished implements the record runtime tool finished operation.
func recordRuntimeToolFinished() {
	runtimeMonitorCounters.activeTools.Add(-1)
}

// maxInt64 implements the max int 64 operation.
func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
