// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly || solaris

package monitor

import (
	"syscall"
	"time"
)

type processCPUSampler struct {
	lastWall time.Time
	lastCPU  time.Duration
}

// processCPUSampler.Percent implements the percent operation for the processCPUSampler receiver.
func (s *processCPUSampler) Percent() float64 {
	now := time.Now()
	cpu, ok := processCPUTime()
	if !ok {
		return 0
	}
	if s.lastWall.IsZero() {
		s.lastWall = now
		s.lastCPU = cpu
		return 0
	}
	wallDelta := now.Sub(s.lastWall)
	cpuDelta := cpu - s.lastCPU
	s.lastWall = now
	s.lastCPU = cpu
	if wallDelta <= 0 || cpuDelta <= 0 {
		return 0
	}
	return (cpuDelta.Seconds() / wallDelta.Seconds()) * 100
}

// processCPUTime implements the process cpu time operation.
func processCPUTime() (time.Duration, bool) {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return 0, false
	}
	return timevalDuration(usage.Utime) + timevalDuration(usage.Stime), true
}

// timevalDuration implements the timeval duration operation.
func timevalDuration(tv syscall.Timeval) time.Duration {
	return time.Duration(tv.Sec)*time.Second + time.Duration(tv.Usec)*time.Microsecond
}
