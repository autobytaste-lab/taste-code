//go:build !darwin && !linux && !freebsd && !netbsd && !openbsd && !dragonfly && !solaris

package monitor

type processCPUSampler struct{}

func (s *processCPUSampler) Percent() float64 { return 0 }
