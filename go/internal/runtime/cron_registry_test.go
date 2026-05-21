package runtime

import "testing"

// TestCronRegistryStartStopLifecycleIsIdempotent verifies the behavior covered by cron
// registry start stop lifecycle is idempotent.
func TestCronRegistryStartStopLifecycleIsIdempotent(t *testing.T) {
	reg := NewCronRegistry()

	reg.Stop()
	reg.Start()
	reg.Start()
	reg.Stop()
	reg.Stop()
	reg.Start()
	reg.Stop()
}
