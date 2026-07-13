// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import "testing"

// TestSandboxAdapterReportsMacOSOrDegraded verifies the behavior covered by sandbox adapter
// reports mac os or degraded.
func TestSandboxAdapterReportsMacOSOrDegraded(t *testing.T) {
	adapter := NewDefaultSandboxAdapter()
	status := adapter.Status()
	if status.Profile != SandboxProfileMacOS && status.Profile != SandboxProfileDegraded {
		t.Fatalf("unexpected sandbox profile %q", status.Profile)
	}
	if status.Message == "" {
		t.Fatalf("sandbox status message is empty")
	}
}
