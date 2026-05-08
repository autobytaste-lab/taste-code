package cron

import (
	"testing"
	"time"
)

func TestCronRegistryStopIsIdempotent(t *testing.T) {
	reg := NewCronRegistry(time.Hour)

	reg.Stop()
	reg.Stop()
}
