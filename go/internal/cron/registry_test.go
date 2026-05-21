package cron

import (
	"testing"
	"time"
)

// TestCronRegistryStopIsIdempotent verifies the behavior covered by cron registry stop is idempotent.
func TestCronRegistryStopIsIdempotent(t *testing.T) {
	reg := NewCronRegistry(time.Hour)

	reg.Stop()
	reg.Stop()
}
