// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package mcp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestLifecycle_New verifies the behavior covered by lifecycle new.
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

// TestLifecycle_Transition verifies the behavior covered by lifecycle transition.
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

// TestLifecycle_RecordError verifies the behavior covered by lifecycle record error.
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

// TestLifecycle_RecordError_Degraded verifies the behavior covered by lifecycle record error degraded.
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

// TestLifecycle_AddTool verifies the behavior covered by lifecycle add tool.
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

// TestLifecycle_AddResource verifies the behavior covered by lifecycle add resource.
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

// TestLifecycle_Summary verifies the behavior covered by lifecycle summary.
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

// TestLifecycle_MarshalJSON verifies the behavior covered by lifecycle marshal json.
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

// TestLifecycle_AllPhases verifies the behavior covered by lifecycle all phases.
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

// TestLifecycle_Phase_String verifies the behavior covered by lifecycle phase string.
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

// TestNewErrorSurface verifies the behavior covered by new error surface.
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

// TestErrorSurface_String verifies the behavior covered by error surface string.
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

// TestErrorSurface_String_NoServerName verifies the behavior covered by error surface string
// no server name.
func TestErrorSurface_String_NoServerName(t *testing.T) {
	err := NewErrorSurface(PhaseShutdown, nil, "graceful shutdown", nil, false)
	s := err.String()
	if s == "" || strings.Contains(s, "server=") {
		t.Error("string should not contain server= when no server name")
	}
}

// TestLifecycle_ConcurrentAccess verifies the behavior covered by lifecycle concurrent access.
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

// TestLifecycle_State_Transitions verifies the behavior covered by lifecycle state transitions.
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

// TestLifecycle_IsRunning_Degraded verifies the behavior covered by lifecycle is running degraded.
func TestLifecycle_IsRunning_Degraded(t *testing.T) {
	l := NewLifecycle()
	l.Transition(StateDegraded, PhaseErrorSurfacing)

	if !l.IsRunning() {
		t.Error("degraded lifecycle should report IsRunning=true")
	}
}

// --- Hardened Validator Tests ---

func TestValidator_PhaseDisplayMatchesSerdeName(t *testing.T) {
	for _, phase := range AllPhases() {
		display := phase.String()
		data, err := json.Marshal(phase)
		if err != nil {
			t.Fatalf("serialize phase: %v", err)
		}
		if string(data) != fmt.Sprintf("%q", display) {
			t.Errorf("phase %v: display=%q, json=%s", phase, display, string(data))
		}
	}
}

// TestValidator_StartupPathToCleanup verifies the behavior covered by validator startup path
// to cleanup.
func TestValidator_StartupPathToCleanup(t *testing.T) {
	v := NewLifecycleValidator()
	phases := []McpLifecyclePhase{
		PhaseConfigLoad, PhaseServerRegistration, PhaseSpawnConnect,
		PhaseInitializeHandshake, PhaseToolDiscovery, PhaseResourceDiscovery,
		PhaseReady, PhaseInvocation, PhaseReady, PhaseShutdown, PhaseCleanup,
	}

	for _, phase := range phases {
		result := v.RunPhase(phase)
		if result.Success == nil {
			t.Errorf("expected success for phase %s, got failure: %+v", phase, result)
		}
	}

	cp := v.CurrentPhase()
	if cp == nil || *cp != PhaseCleanup {
		t.Errorf("current phase should be Cleanup, got %v", cp)
	}

	for _, phase := range []McpLifecyclePhase{
		PhaseConfigLoad, PhaseServerRegistration, PhaseSpawnConnect,
		PhaseInitializeHandshake, PhaseToolDiscovery, PhaseResourceDiscovery,
		PhaseReady, PhaseInvocation, PhaseShutdown, PhaseCleanup,
	} {
		if v.PhaseTimestamp(phase) == nil {
			t.Errorf("phase timestamp should exist for %s", phase)
		}
	}
}

// TestValidator_SkipResourceDiscoveryToReady verifies the behavior covered by validator skip
// resource discovery to ready.
func TestValidator_SkipResourceDiscoveryToReady(t *testing.T) {
	v := NewLifecycleValidator()
	for _, phase := range []McpLifecyclePhase{
		PhaseConfigLoad, PhaseServerRegistration, PhaseSpawnConnect,
		PhaseInitializeHandshake, PhaseToolDiscovery,
	} {
		result := v.RunPhase(phase)
		if result.Success == nil {
			t.Fatalf("expected success for %s", phase)
		}
	}

	result := v.RunPhase(PhaseReady)
	if result.Success == nil {
		t.Fatalf("expected success skipping resource_discovery, got: %+v", result)
	}

	cp := v.CurrentPhase()
	if cp == nil || *cp != PhaseReady {
		t.Errorf("current phase should be Ready, got %v", cp)
	}
}

// TestValidator_ValidTransitions verifies the behavior covered by validator valid transitions.
func TestValidator_ValidTransitions(t *testing.T) {
	valid := []struct {
		from, to McpLifecyclePhase
	}{
		{PhaseConfigLoad, PhaseServerRegistration},
		{PhaseServerRegistration, PhaseSpawnConnect},
		{PhaseSpawnConnect, PhaseInitializeHandshake},
		{PhaseInitializeHandshake, PhaseToolDiscovery},
		{PhaseToolDiscovery, PhaseResourceDiscovery},
		{PhaseToolDiscovery, PhaseReady},
		{PhaseResourceDiscovery, PhaseReady},
		{PhaseReady, PhaseInvocation},
		{PhaseInvocation, PhaseReady},
		{PhaseErrorSurfacing, PhaseReady},
		{PhaseErrorSurfacing, PhaseShutdown},
		{PhaseShutdown, PhaseCleanup},
	}

	for _, tt := range valid {
		if !ValidatePhaseTransition(tt.from, tt.to) {
			t.Errorf("transition %s -> %s should be valid", tt.from, tt.to)
		}
	}

	if ValidatePhaseTransition(PhaseReady, PhaseConfigLoad) {
		t.Error("Ready -> ConfigLoad should be invalid")
	}
	if ValidatePhaseTransition(PhaseCleanup, PhaseReady) {
		t.Error("Cleanup -> Ready should be invalid")
	}
}

// TestValidator_InvalidTransitionRecordsFailure verifies the behavior covered by validator
// invalid transition records failure.
func TestValidator_InvalidTransitionRecordsFailure(t *testing.T) {
	v := NewLifecycleValidator()
	v.RunPhase(PhaseConfigLoad)
	v.RunPhase(PhaseServerRegistration)

	result := v.RunPhase(PhaseReady)
	if result.Failure == nil {
		t.Fatalf("expected failure for invalid transition, got: %+v", result)
	}

	if result.Failure.Phase != PhaseReady {
		t.Errorf("failure phase should be Ready, got %v", result.Failure.Phase)
	}
	if result.Failure.Error.Recoverable {
		t.Error("failure should not be recoverable")
	}
	if result.Failure.Error.Context["from"] != "server_registration" {
		t.Errorf("context from should be server_registration, got %q", result.Failure.Error.Context["from"])
	}
	if result.Failure.Error.Context["to"] != "ready" {
		t.Errorf("context to should be ready, got %q", result.Failure.Error.Context["to"])
	}

	cp := v.CurrentPhase()
	if cp == nil || *cp != PhaseErrorSurfacing {
		t.Errorf("current phase should be ErrorSurfacing, got %v", cp)
	}

	if len(v.ErrorsForPhase(PhaseReady)) != 1 {
		t.Errorf("expected 1 error for Ready phase, got %d", len(v.ErrorsForPhase(PhaseReady)))
	}
}

// TestValidator_FailurePerPhase verifies the behavior covered by validator failure per phase.
func TestValidator_FailurePerPhase(t *testing.T) {
	v := NewLifecycleValidator()

	for _, phase := range AllPhases() {
		serverName := "alpha"
		recoverable := phase == PhaseResourceDiscovery
		err := NewErrorSurface(phase, &serverName, fmt.Sprintf("failure at %s", phase), map[string]string{"server": "alpha"}, recoverable)
		result := v.RecordFailure(err)

		if result.Failure == nil {
			t.Fatalf("expected failure for phase %s", phase)
		}
		if result.Failure.Phase != phase {
			t.Errorf("failure phase should be %s, got %v", phase, result.Failure.Phase)
		}
		if result.Failure.Error.Recoverable != recoverable {
			t.Errorf("recoverable mismatch for %s: expected %v, got %v", phase, recoverable, result.Failure.Error.Recoverable)
		}
	}
}

// TestValidator_TimeoutPreservesDuration verifies the behavior covered by validator timeout
// preserves duration.
func TestValidator_TimeoutPreservesDuration(t *testing.T) {
	v := NewLifecycleValidator()
	waited := 250 * time.Millisecond
	serverName := "alpha"

	result := v.RecordTimeout(PhaseSpawnConnect, waited, &serverName, map[string]string{"attempt": "1"})
	if result.Timeout == nil {
		t.Fatalf("expected timeout result, got: %+v", result)
	}

	if result.Timeout.Phase != PhaseSpawnConnect {
		t.Errorf("timeout phase should be SpawnConnect, got %v", result.Timeout.Phase)
	}
	if !result.Timeout.Error.Recoverable {
		t.Error("timeout should be recoverable")
	}
	if result.Timeout.Error.ServerName == nil || *result.Timeout.Error.ServerName != "alpha" {
		t.Error("server name should be alpha")
	}

	errors := v.ErrorsForPhase(PhaseSpawnConnect)
	if len(errors) != 1 {
		t.Errorf("expected 1 error, got %d", len(errors))
	}
	if errors[0].Context["waited_ms"] != "250" {
		t.Errorf("waited_ms should be 250, got %q", errors[0].Context["waited_ms"])
	}

	cp := v.CurrentPhase()
	if cp == nil || *cp != PhaseErrorSurfacing {
		t.Errorf("current phase should be ErrorSurfacing, got %v", cp)
	}
}

// TestValidator_DegradedReportMissingTools verifies the behavior covered by validator degraded
// report missing tools.
func TestValidator_DegradedReportMissingTools(t *testing.T) {
	failed := []McpFailedServer{{
		ServerName: "broken",
		Phase:      PhaseInitializeHandshake,
		Error:      NewErrorSurface(PhaseInitializeHandshake, strPtr("broken"), "initialize failed", map[string]string{"reason": "broken pipe"}, false),
	}}

	report := NewDegradedReport(
		[]string{"alpha", "beta", "alpha"},
		failed,
		[]string{"alpha.echo", "beta.search", "alpha.echo"},
		[]string{"alpha.echo", "beta.search", "broken.fetch"},
	)

	if len(report.WorkingServers) != 2 || report.WorkingServers[0] != "alpha" || report.WorkingServers[1] != "beta" {
		t.Errorf("working servers mismatch: %v", report.WorkingServers)
	}
	if len(report.FailedServers) != 1 || report.FailedServers[0].ServerName != "broken" {
		t.Errorf("failed servers mismatch: %v", report.FailedServers)
	}
	if len(report.AvailableTools) != 2 || report.AvailableTools[0] != "alpha.echo" || report.AvailableTools[1] != "beta.search" {
		t.Errorf("available tools mismatch: %v", report.AvailableTools)
	}
	if len(report.MissingTools) != 1 || report.MissingTools[0] != "broken.fetch" {
		t.Errorf("missing tools mismatch: %v", report.MissingTools)
	}
}

// TestValidator_RecoverableFailureAllowsShutdown verifies the behavior covered by validator
// recoverable failure allows shutdown.
func TestValidator_RecoverableFailureAllowsShutdown(t *testing.T) {
	v := NewLifecycleValidator()
	for _, phase := range []McpLifecyclePhase{
		PhaseConfigLoad, PhaseServerRegistration, PhaseSpawnConnect,
		PhaseInitializeHandshake, PhaseToolDiscovery,
	} {
		result := v.RunPhase(phase)
		if result.Success == nil {
			t.Fatalf("expected success for %s", phase)
		}
	}

	serverName := "alpha"
	v.RecordFailure(NewErrorSurface(PhaseResourceDiscovery, &serverName, "resource listing failed", map[string]string{"reason": "timeout"}, true))

	shutdown := v.RunPhase(PhaseShutdown)
	if shutdown.Success == nil {
		t.Errorf("shutdown should succeed after recoverable failure, got: %+v", shutdown)
	}

	cleanup := v.RunPhase(PhaseCleanup)
	if cleanup.Success == nil {
		t.Errorf("cleanup should succeed, got: %+v", cleanup)
	}

	cp := v.CurrentPhase()
	if cp == nil || *cp != PhaseCleanup {
		t.Errorf("current phase should be Cleanup, got %v", cp)
	}
}

// TestValidator_NonRecoverableFailureRejectsResume verifies the behavior covered by validator
// non recoverable failure rejects resume.
func TestValidator_NonRecoverableFailureRejectsResume(t *testing.T) {
	v := NewLifecycleValidator()
	for _, phase := range []McpLifecyclePhase{
		PhaseConfigLoad, PhaseServerRegistration, PhaseSpawnConnect,
		PhaseInitializeHandshake, PhaseToolDiscovery, PhaseReady,
	} {
		result := v.RunPhase(phase)
		if result.Success == nil {
			t.Fatalf("expected success for %s", phase)
		}
	}

	serverName := "alpha"
	v.RecordFailure(NewErrorSurface(PhaseInvocation, &serverName, "tool call corrupted the session", map[string]string{"reason": "invalid frame"}, false))

	result := v.RunPhase(PhaseReady)
	if result.Failure == nil {
		t.Fatalf("expected failure when resuming after non-recoverable error, got: %+v", result)
	}
	if result.Failure.Phase != PhaseReady {
		t.Errorf("failure phase should be Ready, got %v", result.Failure.Phase)
	}
	if result.Failure.Error.Recoverable {
		t.Error("failure should not be recoverable")
	}
	if !strings.Contains(result.Failure.Error.Message, "non-recoverable") {
		t.Errorf("error message should mention non-recoverable, got: %s", result.Failure.Error.Message)
	}

	cp := v.CurrentPhase()
	if cp == nil || *cp != PhaseErrorSurfacing {
		t.Errorf("current phase should be ErrorSurfacing, got %v", cp)
	}
}

// TestValidator_RecoverableFailureAllowsResume verifies the behavior covered by validator
// recoverable failure allows resume.
func TestValidator_RecoverableFailureAllowsResume(t *testing.T) {
	v := NewLifecycleValidator()
	for _, phase := range []McpLifecyclePhase{
		PhaseConfigLoad, PhaseServerRegistration, PhaseSpawnConnect,
		PhaseInitializeHandshake, PhaseToolDiscovery, PhaseReady,
	} {
		result := v.RunPhase(phase)
		if result.Success == nil {
			t.Fatalf("expected success for %s", phase)
		}
	}

	serverName := "alpha"
	v.RecordFailure(NewErrorSurface(PhaseInvocation, &serverName, "tool call failed but can be retried", map[string]string{"reason": "upstream timeout"}, true))

	result := v.RunPhase(PhaseReady)
	if result.Success == nil {
		t.Fatalf("expected success when resuming after recoverable error, got: %+v", result)
	}

	cp := v.CurrentPhase()
	if cp == nil || *cp != PhaseReady {
		t.Errorf("current phase should be Ready, got %v", cp)
	}
}

// TestValidator_ErrorSurfaceDisplay verifies the behavior covered by validator error surface display.
func TestValidator_ErrorSurfaceDisplay(t *testing.T) {
	serverName := "alpha"
	err := NewErrorSurface(PhaseSpawnConnect, &serverName, "process exited early", map[string]string{"exit_code": "1"}, true)

	s := err.String()
	if !strings.Contains(s, "spawn_connect") {
		t.Errorf("display should contain phase: %s", s)
	}
	if !strings.Contains(s, "process exited early") {
		t.Errorf("display should contain message: %s", s)
	}
	if !strings.Contains(s, "server: alpha") {
		t.Errorf("display should contain server: %s", s)
	}
	if !strings.Contains(s, "recoverable") {
		t.Errorf("display should contain recoverable flag: %s", s)
	}
}

// strPtr implements the str ptr operation.
func strPtr(s string) *string {
	return &s
}
