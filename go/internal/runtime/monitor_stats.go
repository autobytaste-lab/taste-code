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

func RuntimeMonitorCounters() MonitorCounters {
	return MonitorCounters{
		ActiveTurns: int(maxInt64(0, runtimeMonitorCounters.activeTurns.Load())),
		ActiveTools: int(maxInt64(0, runtimeMonitorCounters.activeTools.Load())),
	}
}

func recordRuntimeTurnStarted() {
	runtimeMonitorCounters.activeTurns.Add(1)
}

func recordRuntimeTurnFinished() {
	runtimeMonitorCounters.activeTurns.Add(-1)
}

func recordRuntimeToolStarted() {
	runtimeMonitorCounters.activeTools.Add(1)
}

func recordRuntimeToolFinished() {
	runtimeMonitorCounters.activeTools.Add(-1)
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
