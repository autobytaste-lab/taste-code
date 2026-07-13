// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// McpLifecyclePhase enum (ConfigLoad → ServerRegistration → SpawnConnect → InitializeHandshake → ToolDiscovery → ResourceDiscovery → Ready → Invocation → ErrorSurfacing → Shutdown → Cleanup) tracks MCP boot sequence progression.
package mcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// McpLifecyclePhase represents a phase in the MCP server lifecycle.
type McpLifecyclePhase int

const (
	PhaseConfigLoad McpLifecyclePhase = iota
	PhaseServerRegistration
	PhaseSpawnConnect
	PhaseInitializeHandshake
	PhaseToolDiscovery
	PhaseResourceDiscovery
	PhaseReady
	PhaseInvocation
	PhaseErrorSurfacing
	PhaseShutdown
	PhaseCleanup
)

// AllPhases returns all lifecycle phases.
func AllPhases() []McpLifecyclePhase {
	return []McpLifecyclePhase{
		PhaseConfigLoad, PhaseServerRegistration, PhaseSpawnConnect,
		PhaseInitializeHandshake, PhaseToolDiscovery, PhaseResourceDiscovery,
		PhaseReady, PhaseInvocation, PhaseErrorSurfacing, PhaseShutdown, PhaseCleanup,
	}
}

// McpLifecyclePhase.String returns the string representation used for display and logging.
func (p McpLifecyclePhase) String() string {
	switch p {
	case PhaseConfigLoad:
		return "config_load"
	case PhaseServerRegistration:
		return "server_registration"
	case PhaseSpawnConnect:
		return "spawn_connect"
	case PhaseInitializeHandshake:
		return "initialize_handshake"
	case PhaseToolDiscovery:
		return "tool_discovery"
	case PhaseResourceDiscovery:
		return "resource_discovery"
	case PhaseReady:
		return "ready"
	case PhaseInvocation:
		return "invocation"
	case PhaseErrorSurfacing:
		return "error_surfacing"
	case PhaseShutdown:
		return "shutdown"
	case PhaseCleanup:
		return "cleanup"
	default:
		return fmt.Sprintf("unknown(%d)", p)
	}
}

// MarshalJSON implements json.Marshaler for lifecycle phases.
func (p McpLifecyclePhase) MarshalJSON() ([]byte, error) {
	return json.Marshal(p.String())
}

// UnmarshalJSON implements json.Unmarshaler for lifecycle phases.
func (p *McpLifecyclePhase) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	switch s {
	case "config_load":
		*p = PhaseConfigLoad
	case "server_registration":
		*p = PhaseServerRegistration
	case "spawn_connect":
		*p = PhaseSpawnConnect
	case "initialize_handshake":
		*p = PhaseInitializeHandshake
	case "tool_discovery":
		*p = PhaseToolDiscovery
	case "resource_discovery":
		*p = PhaseResourceDiscovery
	case "ready":
		*p = PhaseReady
	case "invocation":
		*p = PhaseInvocation
	case "error_surfacing":
		*p = PhaseErrorSurfacing
	case "shutdown":
		*p = PhaseShutdown
	case "cleanup":
		*p = PhaseCleanup
	default:
		*p = McpLifecyclePhase(len(AllPhases()))
	}
	return nil
}

// McpErrorSurface records an error that occurred during a specific lifecycle phase.
type McpErrorSurface struct {
	Phase       McpLifecyclePhase `json:"phase"`
	ServerName  *string           `json:"server_name,omitempty"`
	Message     string            `json:"message"`
	Context     map[string]string `json:"context,omitempty"`
	Recoverable bool              `json:"recoverable"`
	Timestamp   int64             `json:"timestamp"`
}

// NewErrorSurface creates a new error surface record.
func NewErrorSurface(phase McpLifecyclePhase, serverName *string, message string, context map[string]string, recoverable bool) McpErrorSurface {
	return McpErrorSurface{
		Phase:       phase,
		ServerName:  serverName,
		Message:     message,
		Context:     context,
		Recoverable: recoverable,
		Timestamp:   time.Now().Unix(),
	}
}

// McpErrorSurface.String returns the string representation used for display and logging.
func (e McpErrorSurface) String() string {
	msg := fmt.Sprintf("MCP lifecycle error during %s: %s", e.Phase.String(), e.Message)
	if e.ServerName != nil {
		msg = fmt.Sprintf("%s (server: %s)", msg, *e.ServerName)
	}
	if len(e.Context) > 0 {
		msg = fmt.Sprintf("%s with context %v", msg, e.Context)
	}
	if e.Recoverable {
		msg = fmt.Sprintf("%s [recoverable]", msg)
	}
	return msg
}

// McpPhaseResult represents the outcome of a lifecycle phase execution.
type McpPhaseResult struct {
	Success *struct {
		Phase    McpLifecyclePhase `json:"phase"`
		Duration float64           `json:"duration_ms"`
	} `json:"success,omitempty"`
	Failure *struct {
		Phase McpLifecyclePhase `json:"phase"`
		Error McpErrorSurface   `json:"error"`
	} `json:"failure,omitempty"`
	Timeout *struct {
		Phase  McpLifecyclePhase `json:"phase"`
		Waited float64           `json:"waited_ms"`
		Error  McpErrorSurface   `json:"error"`
	} `json:"timeout,omitempty"`
}

// PhaseResult returns the phase from any result type.
func (r *McpPhaseResult) Phase() McpLifecyclePhase {
	if r.Success != nil {
		return r.Success.Phase
	}
	if r.Failure != nil {
		return r.Failure.Phase
	}
	if r.Timeout != nil {
		return r.Timeout.Phase
	}
	return McpLifecyclePhase(0)
}

// McpFailedServer records a server that failed during lifecycle.
type McpFailedServer struct {
	ServerName string            `json:"server_name"`
	Phase      McpLifecyclePhase `json:"phase"`
	Error      McpErrorSurface   `json:"error"`
}

// McpDegradedReport summarizes the health of multiple MCP servers.
type McpDegradedReport struct {
	WorkingServers []string          `json:"working_servers"`
	FailedServers  []McpFailedServer `json:"failed_servers"`
	AvailableTools []string          `json:"available_tools"`
	MissingTools   []string          `json:"missing_tools"`
}

// NewDegradedReport creates a report deduplicating and sorting server/tool lists,
// and computing missing tools.
func NewDegradedReport(
	workingServers []string,
	failedServers []McpFailedServer,
	availableTools []string,
	expectedTools []string,
) McpDegradedReport {
	workingServers = dedupeSorted(workingServers)
	availableTools = dedupeSorted(availableTools)
	availableSet := make(map[string]struct{})
	for _, t := range availableTools {
		availableSet[t] = struct{}{}
	}
	expectedTools = dedupeSorted(expectedTools)
	var missingTools []string
	for _, t := range expectedTools {
		if _, ok := availableSet[t]; !ok {
			missingTools = append(missingTools, t)
		}
	}
	return McpDegradedReport{
		WorkingServers: workingServers,
		FailedServers:  failedServers,
		AvailableTools: availableTools,
		MissingTools:   missingTools,
	}
}

// McpLifecycleValidator is the hardened lifecycle state machine.
// It validates phase transitions, tracks errors per phase, and supports
// recoverable/non-recoverable failure semantics.
type McpLifecycleValidator struct {
	mu              sync.Mutex
	currentPhase    *McpLifecyclePhase
	phaseErrors     map[McpLifecyclePhase][]McpErrorSurface
	phaseTimestamps map[McpLifecyclePhase]int64
	phaseResults    []*McpPhaseResult
}

// NewLifecycleValidator creates a new hardened lifecycle validator.
func NewLifecycleValidator() *McpLifecycleValidator {
	return &McpLifecycleValidator{
		phaseErrors:     make(map[McpLifecyclePhase][]McpErrorSurface),
		phaseTimestamps: make(map[McpLifecyclePhase]int64),
	}
}

// CurrentPhase returns the current lifecycle phase.
func (v *McpLifecycleValidator) CurrentPhase() *McpLifecyclePhase {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.currentPhase
}

// ErrorsForPhase returns recorded errors for a specific phase.
func (v *McpLifecycleValidator) ErrorsForPhase(phase McpLifecyclePhase) []McpErrorSurface {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.phaseErrors[phase]
}

// Results returns all phase results.
func (v *McpLifecycleValidator) Results() []*McpPhaseResult {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.phaseResults
}

// PhaseTimestamp returns the timestamp for a phase.
func (v *McpLifecycleValidator) PhaseTimestamp(phase McpLifecyclePhase) *int64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	if ts, ok := v.phaseTimestamps[phase]; ok {
		return &ts
	}
	return nil
}

// ValidatePhaseTransition checks if a phase transition is valid.
func ValidatePhaseTransition(from, to McpLifecyclePhase) bool {
	switch {
	// Valid startup path
	case from == PhaseConfigLoad && to == PhaseServerRegistration:
		return true
	case from == PhaseServerRegistration && to == PhaseSpawnConnect:
		return true
	case from == PhaseSpawnConnect && to == PhaseInitializeHandshake:
		return true
	case from == PhaseInitializeHandshake && to == PhaseToolDiscovery:
		return true
	case from == PhaseToolDiscovery && to == PhaseResourceDiscovery:
		return true
	case from == PhaseToolDiscovery && to == PhaseReady:
		return true
	case from == PhaseResourceDiscovery && to == PhaseReady:
		return true
	case from == PhaseReady && to == PhaseInvocation:
		return true
	case from == PhaseInvocation && to == PhaseReady:
		return true
	case from == PhaseErrorSurfacing && to == PhaseReady:
		return true
	case from == PhaseErrorSurfacing && to == PhaseShutdown:
		return true
	case from == PhaseShutdown && to == PhaseCleanup:
		return true
	// Any phase (except cleanup) can go to shutdown
	case to == PhaseShutdown && from != PhaseCleanup:
		return true
	// Any phase (except cleanup and shutdown) can go to error_surfacing
	case to == PhaseErrorSurfacing && from != PhaseCleanup && from != PhaseShutdown:
		return true
	default:
		return false
	}
}

// RunPhase executes a lifecycle phase with validation.
func (v *McpLifecycleValidator) RunPhase(phase McpLifecyclePhase) *McpPhaseResult {
	v.mu.Lock()
	defer v.mu.Unlock()

	started := time.Now()

	// Validate transition
	if v.currentPhase != nil {
		if !ValidatePhaseTransition(*v.currentPhase, phase) {
			return v.recordFailureLocked(McpErrorSurface{
				Phase:       phase,
				Message:     fmt.Sprintf("invalid MCP lifecycle transition from %s to %s", v.currentPhase.String(), phase.String()),
				Context:     map[string]string{"from": v.currentPhase.String(), "to": phase.String()},
				Recoverable: false,
			})
		}

		// Prevent returning to ready after a non-recoverable failure
		if *v.currentPhase == PhaseErrorSurfacing && phase == PhaseReady {
			if !v.canResumeAfterErrorLocked() {
				return v.recordFailureLocked(McpErrorSurface{
					Phase:       phase,
					Message:     "cannot return to ready after a non-recoverable MCP lifecycle failure",
					Context:     map[string]string{"from": v.currentPhase.String(), "to": phase.String()},
					Recoverable: false,
				})
			}
		}
	} else {
		// Must start with ConfigLoad
		if phase != PhaseConfigLoad {
			return v.recordFailureLocked(McpErrorSurface{
				Phase:       phase,
				Message:     fmt.Sprintf("invalid initial MCP lifecycle phase %s", phase.String()),
				Context:     map[string]string{"phase": phase.String()},
				Recoverable: false,
			})
		}
	}

	v.currentPhase = &phase
	v.phaseTimestamps[phase] = time.Now().Unix()

	result := &McpPhaseResult{
		Success: &struct {
			Phase    McpLifecyclePhase `json:"phase"`
			Duration float64           `json:"duration_ms"`
		}{
			Phase:    phase,
			Duration: float64(time.Since(started).Milliseconds()),
		},
	}
	v.phaseResults = append(v.phaseResults, result)
	return result
}

// RecordFailure records a failure for a phase.
func (v *McpLifecycleValidator) RecordFailure(error McpErrorSurface) *McpPhaseResult {
	v.mu.Lock()
	defer v.mu.Unlock()

	v.phaseErrors[error.Phase] = append(v.phaseErrors[error.Phase], error)
	v.currentPhase = Ptr(PhaseErrorSurfacing)

	result := &McpPhaseResult{
		Failure: &struct {
			Phase McpLifecyclePhase `json:"phase"`
			Error McpErrorSurface   `json:"error"`
		}{
			Phase: error.Phase,
			Error: error,
		},
	}
	v.phaseResults = append(v.phaseResults, result)
	return result
}

// RecordTimeout records a timeout for a phase.
func (v *McpLifecycleValidator) RecordTimeout(phase McpLifecyclePhase, waited time.Duration, serverName *string, context map[string]string) *McpPhaseResult {
	v.mu.Lock()
	defer v.mu.Unlock()

	if context == nil {
		context = make(map[string]string)
	}
	context["waited_ms"] = fmt.Sprintf("%d", waited.Milliseconds())

	err := McpErrorSurface{
		Phase:       phase,
		ServerName:  serverName,
		Message:     fmt.Sprintf("MCP lifecycle phase %s timed out after %d ms", phase.String(), waited.Milliseconds()),
		Context:     context,
		Recoverable: true,
		Timestamp:   time.Now().Unix(),
	}

	v.phaseErrors[phase] = append(v.phaseErrors[phase], err)
	v.currentPhase = Ptr(PhaseErrorSurfacing)

	result := &McpPhaseResult{
		Timeout: &struct {
			Phase  McpLifecyclePhase `json:"phase"`
			Waited float64           `json:"waited_ms"`
			Error  McpErrorSurface   `json:"error"`
		}{
			Phase:  phase,
			Waited: float64(waited.Milliseconds()),
			Error:  err,
		},
	}
	v.phaseResults = append(v.phaseResults, result)
	return result
}

// CanResumeAfterError returns whether the lifecycle can resume to ready
// after the most recent error.
func (v *McpLifecycleValidator) CanResumeAfterError() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.canResumeAfterErrorLocked()
}

// McpLifecycleValidator.canResumeAfterErrorLocked implements the can resume after error locked
// operation for the McpLifecycleValidator receiver.
func (v *McpLifecycleValidator) canResumeAfterErrorLocked() bool {
	if len(v.phaseResults) == 0 {
		return false
	}
	last := v.phaseResults[len(v.phaseResults)-1]
	if last.Failure != nil {
		return last.Failure.Error.Recoverable
	}
	if last.Timeout != nil {
		return last.Timeout.Error.Recoverable
	}
	return false
}

// McpLifecycleValidator.recordFailureLocked implements the record failure locked operation for
// the McpLifecycleValidator receiver.
func (v *McpLifecycleValidator) recordFailureLocked(error McpErrorSurface) *McpPhaseResult {
	v.phaseErrors[error.Phase] = append(v.phaseErrors[error.Phase], error)
	v.currentPhase = Ptr(PhaseErrorSurfacing)

	result := &McpPhaseResult{
		Failure: &struct {
			Phase McpLifecyclePhase `json:"phase"`
			Error McpErrorSurface   `json:"error"`
		}{
			Phase: error.Phase,
			Error: error,
		},
	}
	v.phaseResults = append(v.phaseResults, result)
	return result
}

// --- Legacy compatibility ---

// McpLifecycle is the legacy lifecycle tracker (kept for API compatibility).
// New code should use McpLifecycleValidator.
type McpLifecycle struct {
	mu            sync.Mutex
	state         State
	currentPhase  McpLifecyclePhase
	errors        []McpErrorSurface
	startedAt     time.Time
	lastActive    time.Time
	toolCount     int
	resourceCount int
}

// NewLifecycle creates a new legacy lifecycle tracker.
func NewLifecycle() *McpLifecycle {
	return &McpLifecycle{
		state:        StateNew,
		currentPhase: PhaseConfigLoad,
		startedAt:    time.Now(),
		lastActive:   time.Now(),
	}
}

// Transition moves to a new phase and state.
func (l *McpLifecycle) Transition(newState State, newPhase McpLifecyclePhase) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.state = newState
	l.currentPhase = newPhase
	l.lastActive = time.Now()
}

// RecordError records an error during a lifecycle phase.
func (l *McpLifecycle) RecordError(phase McpLifecyclePhase, serverName *string, message string, context map[string]string, recoverable bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	err := NewErrorSurface(phase, serverName, message, context, recoverable)
	l.errors = append(l.errors, err)

	if (l.state == StateRunning || l.state == StateDegraded) &&
		(phase == PhaseInvocation || phase == PhaseErrorSurfacing) {
		l.state = StateDegraded
	}
}

// AddTool records a discovered tool.
func (l *McpLifecycle) AddTool() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.toolCount++
}

// AddResource records a discovered resource.
func (l *McpLifecycle) AddResource() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.resourceCount++
}

// State returns the current lifecycle state.
func (l *McpLifecycle) State() State {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.state
}

// CurrentPhase returns the current phase.
func (l *McpLifecycle) CurrentPhase() McpLifecyclePhase {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.currentPhase
}

// Errors returns a copy of recorded errors.
func (l *McpLifecycle) Errors() []McpErrorSurface {
	l.mu.Lock()
	defer l.mu.Unlock()
	cpy := make([]McpErrorSurface, len(l.errors))
	copy(cpy, l.errors)
	return cpy
}

// ToolCount returns the number of discovered tools.
func (l *McpLifecycle) ToolCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.toolCount
}

// ResourceCount returns the number of discovered resources.
func (l *McpLifecycle) ResourceCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.resourceCount
}

// IsRunning returns true if in running or degraded state.
func (l *McpLifecycle) IsRunning() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.state == StateRunning || l.state == StateDegraded
}

// Summary returns a JSON-serializable summary of the lifecycle state.
func (l *McpLifecycle) Summary() map[string]interface{} {
	l.mu.Lock()
	defer l.mu.Unlock()

	summary := map[string]interface{}{
		"state":          l.state.String(),
		"current_phase":  l.currentPhase.String(),
		"tool_count":     l.toolCount,
		"resource_count": l.resourceCount,
		"errors":         len(l.errors),
	}

	if !l.startedAt.IsZero() {
		summary["uptime_seconds"] = time.Since(l.startedAt).Seconds()
	}

	return summary
}

// MarshalJSON implements json.Marshaler for lifecycle summary.
func (l *McpLifecycle) MarshalJSON() ([]byte, error) {
	return json.Marshal(l.Summary())
}

// Ptr returns a pointer to the given value.
func Ptr[T any](v T) *T {
	return &v
}

// dedupeSorted implements the dedupe sorted operation.
func dedupeSorted(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	sort.Strings(values)
	out := values[:1]
	for i := 1; i < len(values); i++ {
		if values[i] != values[i-1] {
			out = append(out, values[i])
		}
	}
	return out
}

// PhaseName returns the snake_case name for a phase.
func PhaseName(p McpLifecyclePhase) string {
	return p.String()
}

// PhaseNames returns all phase names in order.
func PhaseNames() []string {
	names := make([]string, len(AllPhases()))
	for i, p := range AllPhases() {
		names[i] = p.String()
	}
	return names
}

// IsPhaseValid checks if a phase transition is valid.
func IsPhaseValid(from, to McpLifecyclePhase) bool {
	return ValidatePhaseTransition(from, to)
}

// BuildDegradedReport builds a degraded report from server/tool data.
func BuildDegradedReport(
	workingServers []string,
	failedServers []McpFailedServer,
	availableTools []string,
	expectedTools []string,
) McpDegradedReport {
	return NewDegradedReport(workingServers, failedServers, availableTools, expectedTools)
}

// IsPhaseName checks if a string matches a known phase name.
func IsPhaseName(name string) bool {
	for _, p := range AllPhases() {
		if p.String() == name {
			return true
		}
	}
	return false
}

// PhaseFromName returns the phase for a given name string.
func PhaseFromName(name string) (McpLifecyclePhase, bool) {
	for _, p := range AllPhases() {
		if p.String() == name {
			return p, true
		}
	}
	return McpLifecyclePhase(0), false
}

// Contains checks if a string slice contains a value.
func Contains(slice []string, val string) bool {
	for _, s := range slice {
		if s == val {
			return true
		}
	}
	return false
}

// ContainsAny checks if any string in a slice matches a prefix pattern (e.g., "mcp__alpha__").
func ContainsAny(haystack []string, needle string) bool {
	for _, h := range haystack {
		if strings.HasPrefix(h, needle) {
			return true
		}
	}
	return false
}

// ContainsAll checks if all needles are present in haystack.
func ContainsAll(haystack []string, needles []string) bool {
	for _, n := range needles {
		found := false
		for _, h := range haystack {
			if h == n {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// MissingOf returns elements in expected that are not in actual.
func MissingOf(actual, expected []string) []string {
	actualSet := make(map[string]struct{})
	for _, a := range actual {
		actualSet[a] = struct{}{}
	}
	var missing []string
	for _, e := range expected {
		if _, ok := actualSet[e]; !ok {
			missing = append(missing, e)
		}
	}
	return missing
}

// DedupeSorted deduplicates and sorts a string slice.
func DedupeSorted(values []string) []string {
	return dedupeSorted(values)
}
