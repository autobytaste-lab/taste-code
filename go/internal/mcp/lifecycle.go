package mcp

import (
	"encoding/json"
	"fmt"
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

// AllPhases returns all lifecycle phases.
func AllPhases() []McpLifecyclePhase {
	return []McpLifecyclePhase{
		PhaseConfigLoad, PhaseServerRegistration, PhaseSpawnConnect,
		PhaseInitializeHandshake, PhaseToolDiscovery, PhaseResourceDiscovery,
		PhaseReady, PhaseInvocation, PhaseErrorSurfacing, PhaseShutdown, PhaseCleanup,
	}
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

func (e McpErrorSurface) String() string {
	msg := fmt.Sprintf("[%s] %s", e.Phase.String(), e.Message)
	if e.ServerName != nil {
		msg = fmt.Sprintf("server=%s %s", *e.ServerName, msg)
	}
	return msg
}

// McpLifecycle tracks the full lifecycle state of an MCP server connection.
type McpLifecycle struct {
	mu          sync.Mutex
	state       State
	currentPhase McpLifecyclePhase
	errors      []McpErrorSurface
	startedAt   time.Time
	lastActive  time.Time
	toolCount   int
	resourceCount int
}

// NewLifecycle creates a new lifecycle tracker.
func NewLifecycle() *McpLifecycle {
	return &McpLifecycle{
		state:       StateNew,
		currentPhase: PhaseConfigLoad,
		startedAt:   time.Now(),
		lastActive:  time.Now(),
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

	// If error occurred during invocation or ready phase, mark as degraded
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
		"state":        l.state.String(),
		"current_phase": l.currentPhase.String(),
		"tool_count":   l.toolCount,
		"resource_count": l.resourceCount,
		"errors":       len(l.errors),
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
