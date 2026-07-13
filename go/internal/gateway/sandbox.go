// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import "runtime"

type SandboxStatus struct {
	Profile SandboxProfile `json:"profile"`
	Enabled bool           `json:"enabled"`
	Message string         `json:"message"`
}

type SandboxAdapter interface {
	Status() SandboxStatus
}

type DefaultSandboxAdapter struct{}

// NewDefaultSandboxAdapter constructs and returns default sandbox adapter.
func NewDefaultSandboxAdapter() DefaultSandboxAdapter {
	return DefaultSandboxAdapter{}
}

// DefaultSandboxAdapter.Status implements the status operation for the DefaultSandboxAdapter receiver.
func (DefaultSandboxAdapter) Status() SandboxStatus {
	if runtime.GOOS == "darwin" {
		return SandboxStatus{Profile: SandboxProfileMacOS, Enabled: true, Message: "macOS sandbox adapter available for project worker policy"}
	}
	return SandboxStatus{Profile: SandboxProfileDegraded, Enabled: false, Message: "OS sandbox adapter degraded on this platform"}
}
