// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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
