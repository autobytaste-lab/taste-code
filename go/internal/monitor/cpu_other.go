// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
//go:build !darwin && !linux && !freebsd && !netbsd && !openbsd && !dragonfly && !solaris

package monitor

type processCPUSampler struct{}

// processCPUSampler.Percent implements the percent operation for the processCPUSampler receiver.
func (s *processCPUSampler) Percent() float64 { return 0 }
