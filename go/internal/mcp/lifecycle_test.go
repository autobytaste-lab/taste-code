package mcp

import (
	"strings"
	"testing"
)

func TestLifecycle_New(t *testing.T) {
	l := NewLifecycle()
	if l == nil {
		t.Fatal("lifecycle should not be nil")
	}
	if l.State() != StateNew {
		t.Errorf("initial state should be new, got %v", l.State())
	}
	if l.CurrentPhase() != PhaseConfigLoad {
		t.Errorf("initial phase should be config_load, got %v", l.CurrentPhase())
	}
	if l.IsRunning() {
		t.Error("new lifecycle should not be running")
	}
}

func TestLifecycle_Transition(t *testing.T) {
	l := NewLifecycle()
	l.Transition(StateRunning, PhaseReady)

	if l.State() != StateRunning {
		t.Errorf("state should be running, got %v", l.State())
	}
	if l.CurrentPhase() != PhaseReady {
		t.Errorf("phase should be ready, got %v", l.CurrentPhase())
	}
	if !l.IsRunning() {
		t.Error("running lifecycle should report IsRunning=true")
	}
}

func TestLifecycle_RecordError(t *testing.T) {
	l := NewLifecycle()
	serverName := "test-server"
	l.RecordError(PhaseInvocation, &serverName, "connection lost", map[string]string{"method": "tools/call"}, true)

	if l.State() != StateNew {
		t.Errorf("state should still be new after error in non-running state, got %v", l.State())
	}

	errors := l.Errors()
	if len(errors) != 1 {
		t.Fatalf("expected 1 error, got %d", len(errors))
	}
	err := errors[0]
	if err.Message != "connection lost" || !err.Recoverable {
		t.Errorf("unexpected error: %+v", err)
	}
}

func TestLifecycle_RecordError_Degraded(t *testing.T) {
	l := NewLifecycle()
	serverName := "test-server"

	// First transition to running
	l.Transition(StateRunning, PhaseReady)

	// Then record an error during invocation - should transition to degraded
	l.RecordError(PhaseInvocation, &serverName, "timeout", nil, true)

	if l.State() != StateDegraded {
		t.Errorf("state should be degraded after error in running state, got %v", l.State())
	}
}

func TestLifecycle_AddTool(t *testing.T) {
	l := NewLifecycle()
	if l.ToolCount() != 0 {
		t.Error("initial tool count should be 0")
	}

	l.AddTool()
	l.AddTool()
	l.AddTool()

	if l.ToolCount() != 3 {
		t.Errorf("expected 3 tools, got %d", l.ToolCount())
	}
}

func TestLifecycle_AddResource(t *testing.T) {
	l := NewLifecycle()
	if l.ResourceCount() != 0 {
		t.Error("initial resource count should be 0")
	}

	l.AddResource()
	l.AddResource()

	if l.ResourceCount() != 2 {
		t.Errorf("expected 2 resources, got %d", l.ResourceCount())
	}
}

func TestLifecycle_Summary(t *testing.T) {
	l := NewLifecycle()
	l.Transition(StateRunning, PhaseReady)
	l.AddTool()
	l.AddResource()
	serverName := "test"
	l.RecordError(PhaseInvocation, &serverName, "error", nil, true)

	summary := l.Summary()
	if summary["state"] != "degraded" {
		t.Errorf("summary state should be 'degraded', got %v", summary["state"])
	}
	if summary["current_phase"] != "ready" {
		t.Errorf("summary phase should be 'ready', got %v", summary["current_phase"])
	}
	if summary["tool_count"].(int) != 1 {
		t.Errorf("summary tool_count should be 1, got %v", summary["tool_count"])
	}
	if summary["resource_count"].(int) != 1 {
		t.Errorf("summary resource_count should be 1, got %v", summary["resource_count"])
	}
	if summary["errors"].(int) != 1 {
		t.Errorf("summary errors should be 1, got %v", summary["errors"])
	}
	if _, ok := summary["uptime_seconds"]; !ok {
		t.Error("summary should contain uptime_seconds")
	}
}

func TestLifecycle_MarshalJSON(t *testing.T) {
	l := NewLifecycle()
	data, err := l.MarshalJSON()
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	if len(data) == 0 {
		t.Error("marshaled data should not be empty")
	}
}

func TestLifecycle_AllPhases(t *testing.T) {
	phases := AllPhases()
	if len(phases) != 11 {
		t.Errorf("expected 11 phases, got %d", len(phases))
	}

	expected := []string{
		"config_load", "server_registration", "spawn_connect",
		"initialize_handshake", "tool_discovery", "resource_discovery",
		"ready", "invocation", "error_surfacing", "shutdown", "cleanup",
	}
	for i, phase := range phases {
		if phase.String() != expected[i] {
			t.Errorf("phase %d: got %q, want %q", i, phase.String(), expected[i])
		}
	}
}

func TestLifecycle_Phase_String(t *testing.T) {
	tests := []struct {
		phase McpLifecyclePhase
		want  string
	}{
		{PhaseConfigLoad, "config_load"},
		{PhaseServerRegistration, "server_registration"},
		{PhaseSpawnConnect, "spawn_connect"},
		{PhaseInitializeHandshake, "initialize_handshake"},
		{PhaseToolDiscovery, "tool_discovery"},
		{PhaseResourceDiscovery, "resource_discovery"},
		{PhaseReady, "ready"},
		{PhaseInvocation, "invocation"},
		{PhaseErrorSurfacing, "error_surfacing"},
		{PhaseShutdown, "shutdown"},
		{PhaseCleanup, "cleanup"},
		{McpLifecyclePhase(99), "unknown(99)"},
	}

	for _, tt := range tests {
		if tt.phase.String() != tt.want {
			t.Errorf("McpLifecyclePhase(%d).String() = %q, want %q", tt.phase, tt.phase.String(), tt.want)
		}
	}
}

func TestNewErrorSurface(t *testing.T) {
	serverName := "test-server"
	err := NewErrorSurface(PhaseToolDiscovery, &serverName, "failed to list tools", map[string]string{"limit": "100"}, false)

	if err.Phase != PhaseToolDiscovery || err.Message != "failed to list tools" {
		t.Errorf("unexpected error surface: %+v", err)
	}
	if err.ServerName == nil || *err.ServerName != "test-server" {
		t.Error("server name should be set")
	}
	if err.Recoverable {
		t.Error("recoverable should be false")
	}
	if err.Timestamp == 0 {
		t.Error("timestamp should be non-zero")
	}
}

func TestErrorSurface_String(t *testing.T) {
	serverName := "my-server"
	err := NewErrorSurface(PhaseInvocation, &serverName, "timeout", nil, true)
	s := err.String()
	if s == "" {
		t.Error("String should not be empty")
	}
	for _, substr := range []string{"invocation", "timeout", "my-server"} {
		if !strings.Contains(s, substr) {
			t.Errorf("error string should contain %q", substr)
		}
	}
}

func TestErrorSurface_String_NoServerName(t *testing.T) {
	err := NewErrorSurface(PhaseShutdown, nil, "graceful shutdown", nil, false)
	s := err.String()
	if s == "" || strings.Contains(s, "server=") {
		t.Error("string should not contain server= when no server name")
	}
}

func TestLifecycle_ConcurrentAccess(t *testing.T) {
	l := NewLifecycle()

	done := make(chan bool, 4)
	go func() {
		for i := 0; i < 100; i++ {
			l.AddTool()
		}
		done <- true
	}()
	go func() {
		for i := 0; i < 100; i++ {
			l.AddResource()
		}
		done <- true
	}()
	go func() {
		for i := 0; i < 100; i++ {
			l.ToolCount()
			l.ResourceCount()
		}
		done <- true
	}()
	go func() {
		serverName := "test"
		for i := 0; i < 100; i++ {
			l.RecordError(PhaseInvocation, &serverName, "error", nil, true)
		}
		done <- true
	}()

	for i := 0; i < 4; i++ {
		<-done
	}

	if l.ToolCount() != 100 || l.ResourceCount() != 100 {
		t.Errorf("unexpected counts: tools=%d, resources=%d", l.ToolCount(), l.ResourceCount())
	}
}

func TestLifecycle_State_Transitions(t *testing.T) {
	l := NewLifecycle()

	transitions := []struct {
		state State
	}{
		{StateStarting},
		{StateRunning},
		{StateDegraded},
		{StateStopping},
		{StateStopped},
	}

	for _, tr := range transitions {
		l.Transition(tr.state, PhaseReady)
		if l.State() != tr.state {
			t.Errorf("state should be %v after transition", tr.state)
		}
	}
}

func TestLifecycle_IsRunning_Degraded(t *testing.T) {
	l := NewLifecycle()
	l.Transition(StateDegraded, PhaseErrorSurfacing)

	if !l.IsRunning() {
		t.Error("degraded lifecycle should report IsRunning=true")
	}
}
