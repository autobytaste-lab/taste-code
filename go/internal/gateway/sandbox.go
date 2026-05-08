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

func NewDefaultSandboxAdapter() DefaultSandboxAdapter {
	return DefaultSandboxAdapter{}
}

func (DefaultSandboxAdapter) Status() SandboxStatus {
	if runtime.GOOS == "darwin" {
		return SandboxStatus{Profile: SandboxProfileMacOS, Enabled: true, Message: "macOS sandbox adapter available for project worker policy"}
	}
	return SandboxStatus{Profile: SandboxProfileDegraded, Enabled: false, Message: "OS sandbox adapter degraded on this platform"}
}
