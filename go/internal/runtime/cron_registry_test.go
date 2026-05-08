package runtime

import "testing"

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
