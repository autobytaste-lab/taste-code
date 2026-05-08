package gateway

import "testing"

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
