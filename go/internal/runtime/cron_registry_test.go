// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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
