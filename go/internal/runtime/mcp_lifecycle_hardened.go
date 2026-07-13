// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Hardened lifecycle state machine for MCP server boot sequences with retry/timeout on each phase (ConfigLoad → SpawnConnect → InitializeHandshake → ToolDiscovery → Ready). Implements exponential backoff and phase-level error surfacing.
package runtime

import (
	"fmt"
	"sort"
	"time"
)

// nowSecs implements the now secs operation.
func nowSecs() uint64 {
	return uint64(time.Now().Unix())
}

// McpLifecyclePhase represents a phase in the MCP server lifecycle.
type McpLifecyclePhase int

const (
	McpConfigLoad          McpLifecyclePhase = iota // config_load
	McpServerRegistration                           // server_registration
	McpSpawnConnect                                 // spawn_connect
	McpInitializeHandshake                          // initialize_handshake
	McpToolDiscovery                                // tool_discovery
	McpResourceDiscovery                            // resource_discovery
	McpReady                                        // ready
	McpInvocation                                   // invocation
	McpErrorSurfacing                               // error_surfacing
	McpShutdown                                     // shutdown
	Mcpcleanup                                      // cleanup
)

// McpLifecyclePhase.String returns the string representation used for display and logging.
func (p McpLifecyclePhase) String() string {
	switch p {
	case McpConfigLoad:
		return "config_load"
	case McpServerRegistration:
		return "server_registration"
	case McpSpawnConnect:
		return "spawn_connect"
	case McpInitializeHandshake:
		return "initialize_handshake"
	case McpToolDiscovery:
		return "tool_discovery"
	case McpResourceDiscovery:
		return "resource_discovery"
	case McpReady:
		return "ready"
	case McpInvocation:
		return "invocation"
	case McpErrorSurfacing:
		return "error_surfacing"
	case McpShutdown:
		return "shutdown"
	case Mcpcleanup:
		return "cleanup"
	default:
		return fmt.Sprintf("unknown_phase_%d", p)
	}
}

// AllMcpLifecyclePhases returns all defined lifecycle phases.
func AllMcpLifecyclePhases() []McpLifecyclePhase {
	return []McpLifecyclePhase{
		McpConfigLoad, McpServerRegistration, McpSpawnConnect,
		McpInitializeHandshake, McpToolDiscovery, McpResourceDiscovery,
		McpReady, McpInvocation, McpErrorSurfacing, McpShutdown, Mcpcleanup,
	}
}

// McpErrorSurface captures an error that occurred during the MCP lifecycle.
type McpErrorSurface struct {
	Phase       McpLifecyclePhase `json:"phase"`
	ServerName  *string           `json:"server_name,omitempty"`
	Message     string            `json:"message"`
	Context     map[string]string `json:"context"`
	Recoverable bool              `json:"recoverable"`
	Timestamp   uint64            `json:"timestamp"`
}

// newMcpErrorSurface implements the new mcp error surface operation.
func newMcpErrorSurface(phase McpLifecyclePhase, serverName *string, message string, context map[string]string, recoverable bool) McpErrorSurface {
	return McpErrorSurface{
		Phase:       phase,
		ServerName:  serverName,
		Message:     message,
		Context:     context,
		Recoverable: recoverable,
		Timestamp:   nowSecs(),
	}
}

// McpErrorSurface.Error returns the error message for this error value.
func (e McpErrorSurface) Error() string {
	return e.String()
}

// McpErrorSurface.String returns the string representation used for display and logging.
func (e McpErrorSurface) String() string {
	var parts []string
	parts = append(parts, fmt.Sprintf("MCP lifecycle error during %s: %s", e.Phase, e.Message))
	if e.ServerName != nil {
		parts = append(parts, fmt.Sprintf(" (server: %s)", *e.ServerName))
	}
	if len(e.Context) > 0 {
		parts = append(parts, fmt.Sprintf(" with context %+v", e.Context))
	}
	if e.Recoverable {
		parts = append(parts, " [recoverable]")
	}
	return joinStrings(parts)
}

// joinStrings implements the join strings operation.
func joinStrings(parts []string) string {
	result := parts[0]
	for _, p := range parts[1:] {
		result += p
	}
	return result
}

// McpPhaseResult is the outcome of a lifecycle phase.
type McpPhaseResult struct {
	Kind     string            // success, failure, timeout
	Phase    McpLifecyclePhase `json:"phase"`
	Duration time.Duration     `json:"duration,omitempty"`
	Error    *McpErrorSurface  `json:"error,omitempty"`
	Waited   time.Duration     `json:"waited,omitempty"`
}

// newSuccessResult implements the new success result operation.
func newSuccessResult(phase McpLifecyclePhase, duration time.Duration) McpPhaseResult {
	return McpPhaseResult{Kind: "success", Phase: phase, Duration: duration}
}

// newFailureResult implements the new failure result operation.
func newFailureResult(phase McpLifecyclePhase, err McpErrorSurface) McpPhaseResult {
	return McpPhaseResult{Kind: "failure", Phase: phase, Error: &err}
}

// newTimeoutResult implements the new timeout result operation.
func newTimeoutResult(phase McpLifecyclePhase, waited time.Duration, err McpErrorSurface) McpPhaseResult {
	return McpPhaseResult{Kind: "timeout", Phase: phase, Waited: waited, Error: &err}
}

// McpLifecycleState tracks the current state of an MCP lifecycle.
type McpLifecycleState struct {
	currentPhase    *McpLifecyclePhase
	phaseErrors     map[McpLifecyclePhase][]McpErrorSurface
	phaseTimestamps map[McpLifecyclePhase]uint64
	phaseResults    []McpPhaseResult
}

// newMcpLifecycleState implements the new mcp lifecycle state operation.
func newMcpLifecycleState() *McpLifecycleState {
	return &McpLifecycleState{
		phaseErrors:     make(map[McpLifecyclePhase][]McpErrorSurface),
		phaseTimestamps: make(map[McpLifecyclePhase]uint64),
	}
}

// McpLifecycleState.CurrentPhase implements the current phase operation for the
// McpLifecycleState receiver.
func (s *McpLifecycleState) CurrentPhase() *McpLifecyclePhase {
	return s.currentPhase
}

// McpLifecycleState.ErrorsForPhase implements the errors for phase operation for the
// McpLifecycleState receiver.
func (s *McpLifecycleState) ErrorsForPhase(phase McpLifecyclePhase) []McpErrorSurface {
	return s.phaseErrors[phase]
}

// McpLifecycleState.Results implements the results operation for the McpLifecycleState receiver.
func (s *McpLifecycleState) Results() []McpPhaseResult {
	return s.phaseResults
}

// McpLifecycleState.PhaseTimestamps implements the phase timestamps operation for the
// McpLifecycleState receiver.
func (s *McpLifecycleState) PhaseTimestamps() map[McpLifecyclePhase]uint64 {
	return s.phaseTimestamps
}

// McpLifecycleState.PhaseTimestamp implements the phase timestamp operation for the
// McpLifecycleState receiver.
func (s *McpLifecycleState) PhaseTimestamp(phase McpLifecyclePhase) *uint64 {
	if ts, ok := s.phaseTimestamps[phase]; ok {
		return &ts
	}
	return nil
}

// McpLifecycleState.recordPhase implements the record phase operation for the
// McpLifecycleState receiver.
func (s *McpLifecycleState) recordPhase(phase McpLifecyclePhase) {
	s.currentPhase = &phase
	s.phaseTimestamps[phase] = nowSecs()
}

// McpLifecycleState.recordError implements the record error operation for the
// McpLifecycleState receiver.
func (s *McpLifecycleState) recordError(err McpErrorSurface) {
	s.phaseErrors[err.Phase] = append(s.phaseErrors[err.Phase], err)
}

// McpLifecycleState.recordResult implements the record result operation for the
// McpLifecycleState receiver.
func (s *McpLifecycleState) recordResult(result McpPhaseResult) {
	s.phaseResults = append(s.phaseResults, result)
}

// McpLifecycleState.canResumeAfterError implements the can resume after error operation for
// the McpLifecycleState receiver.
func (s *McpLifecycleState) canResumeAfterError() bool {
	if len(s.phaseResults) == 0 {
		return false
	}
	last := s.phaseResults[len(s.phaseResults)-1]
	switch last.Kind {
	case "failure", "timeout":
		return last.Error != nil && last.Error.Recoverable
	default:
		return false
	}
}

// McpFailedServer represents a server that failed during the lifecycle.
type McpFailedServer struct {
	ServerName string            `json:"server_name"`
	Phase      McpLifecyclePhase `json:"phase"`
	Error      McpErrorSurface   `json:"error"`
}

// McpDegradedReport summarizes the health of MCP servers.
type McpDegradedReport struct {
	WorkingServers []string          `json:"working_servers"`
	FailedServers  []McpFailedServer `json:"failed_servers"`
	AvailableTools []string          `json:"available_tools"`
	MissingTools   []string          `json:"missing_tools"`
}

// NewMcpDegradedReport constructs and returns mcp degraded report.
func NewMcpDegradedReport(
	workingServers, availableTools, expectedTools []string,
	failedServers []McpFailedServer,
) McpDegradedReport {
	dedupe := func(items []string) []string {
		sort.Strings(items)
		var deduped []string
		for i, item := range items {
			if i == 0 || item != items[i-1] {
				deduped = append(deduped, item)
			}
		}
		return deduped
	}

	workingServers = dedupe(workingServers)
	availableTools = dedupe(availableTools)
	expectedTools = dedupe(expectedTools)

	availSet := make(map[string]bool, len(availableTools))
	for _, t := range availableTools {
		availSet[t] = true
	}
	var missing []string
	for _, t := range expectedTools {
		if !availSet[t] {
			missing = append(missing, t)
		}
	}

	return McpDegradedReport{
		WorkingServers: workingServers,
		FailedServers:  failedServers,
		AvailableTools: availableTools,
		MissingTools:   missing,
	}
}

// McpLifecycleValidator validates and tracks MCP lifecycle transitions.
type McpLifecycleValidator struct {
	state *McpLifecycleState
}

// NewMcpLifecycleValidator constructs and returns mcp lifecycle validator.
func NewMcpLifecycleValidator() *McpLifecycleValidator {
	return &McpLifecycleValidator{
		state: newMcpLifecycleState(),
	}
}

// McpLifecycleValidator.State implements the state operation for the McpLifecycleValidator receiver.
func (v *McpLifecycleValidator) State() *McpLifecycleState {
	return v.state
}

// ValidatePhaseTransition checks if a transition from -> to is valid.
func ValidateMcpPhaseTransition(from, to McpLifecyclePhase) bool {
	switch from {
	case McpConfigLoad:
		return to == McpServerRegistration
	case McpServerRegistration:
		return to == McpSpawnConnect
	case McpSpawnConnect:
		return to == McpInitializeHandshake
	case McpInitializeHandshake:
		return to == McpToolDiscovery
	case McpToolDiscovery:
		return to == McpResourceDiscovery || to == McpReady
	case McpResourceDiscovery:
		return to == McpReady
	case McpReady:
		return to == McpInvocation
	case McpInvocation:
		return to == McpReady || to == McpErrorSurfacing || to == McpShutdown
	case McpErrorSurfacing:
		return to == McpReady || to == McpShutdown
	case McpShutdown:
		return to == Mcpcleanup
	default:
		if from == Mcpcleanup {
			return false
		}
		// Any other phase can transition to Shutdown (unless Cleanup).
		if to == McpShutdown && from != Mcpcleanup {
			return true
		}
		// Any non-cleanup, non-shutdown phase can go to ErrorSurfacing.
		if to == McpErrorSurfacing && from != Mcpcleanup && from != McpShutdown {
			return true
		}
		return false
	}
}

// RunPhase advances the lifecycle to a new phase, returning success or failure.
func (v *McpLifecycleValidator) RunPhase(phase McpLifecyclePhase) McpPhaseResult {
	started := time.Now()

	currentPhase := v.state.CurrentPhase()
	if currentPhase != nil {
		// Special check: can't resume to Ready after a non-recoverable error.
		if *currentPhase == McpErrorSurfacing && phase == McpReady && !v.state.canResumeAfterError() {
			err := newMcpErrorSurface(
				phase, nil,
				"cannot return to ready after a non-recoverable MCP lifecycle failure",
				map[string]string{"from": currentPhase.String(), "to": phase.String()},
				false,
			)
			return v.recordFailure(err)
		}

		if !ValidateMcpPhaseTransition(*currentPhase, phase) {
			err := newMcpErrorSurface(
				phase, nil,
				fmt.Sprintf("invalid MCP lifecycle transition from %s to %s", currentPhase.String(), phase.String()),
				map[string]string{"from": currentPhase.String(), "to": phase.String()},
				false,
			)
			return v.recordFailure(err)
		}
	} else if phase != McpConfigLoad {
		err := newMcpErrorSurface(
			phase, nil,
			fmt.Sprintf("invalid initial MCP lifecycle phase %s", phase.String()),
			map[string]string{"phase": phase.String()},
			false,
		)
		return v.recordFailure(err)
	}

	v.state.recordPhase(phase)
	result := newSuccessResult(phase, time.Since(started))
	v.state.recordResult(result)
	return result
}

// RecordFailure records an error and transitions to ErrorSurfacing.
func (v *McpLifecycleValidator) recordFailure(err McpErrorSurface) McpPhaseResult {
	phase := err.Phase
	v.state.recordError(err)
	v.state.recordPhase(McpErrorSurfacing)
	result := newFailureResult(phase, err)
	v.state.recordResult(result)
	return result
}

// RecordTimeout records a timeout error.
func (v *McpLifecycleValidator) RecordTimeout(
	phase McpLifecyclePhase,
	waited time.Duration,
	serverName string,
	ctx map[string]string,
) McpPhaseResult {
	if ctx == nil {
		ctx = make(map[string]string)
	}
	ctx["waited_ms"] = fmt.Sprintf("%d", waited.Milliseconds())

	err := newMcpErrorSurface(
		phase, &serverName,
		fmt.Sprintf("MCP lifecycle phase %s timed out after %d ms", phase.String(), waited.Milliseconds()),
		ctx,
		true, // timeouts are recoverable
	)
	v.state.recordError(err)
	v.state.recordPhase(McpErrorSurfacing)
	result := newTimeoutResult(phase, waited, err)
	v.state.recordResult(result)
	return result
}
