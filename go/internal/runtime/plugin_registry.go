// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// ProjectContext loads .tastecode/skills/*.md and CLAUDE.md as context files for injection into system prompts. ContextFile holds path and content of each loaded instruction file.
package runtime

import (
	"fmt"
	"sync"
	"time"
)

// ServerStatus indicates the health of an MCP server.
type ServerStatus int

const (
	ServerHealthy  ServerStatus = iota // Fully operational
	ServerDegraded                     // Operational with issues
	ServerFailed                       // Unavailable
)

// ServerStatus.String returns the string representation used for display and logging.
func (s ServerStatus) String() string {
	switch s {
	case ServerHealthy:
		return "healthy"
	case ServerDegraded:
		return "degraded"
	default:
		return "failed"
	}
}

// ServerHealth tracks the health of a single MCP server.
type ServerHealth struct {
	ServerName   string
	Status       ServerStatus
	Capabilities []string // tool/resource names this server provides
	LastError    string
}

// PluginState represents the lifecycle state of a plugin.
type PluginState int

const (
	PluginUnconfigured PluginState = iota
	PluginValidated
	PluginStarting
	PluginHealthy
	PluginDegraded
	PluginFailed
	PluginShuttingDown
	PluginStopped
)

// PluginState.String returns the string representation used for display and logging.
func (s PluginState) String() string {
	switch s {
	case PluginUnconfigured:
		return "unconfigured"
	case PluginValidated:
		return "validated"
	case PluginStarting:
		return "starting"
	case PluginHealthy:
		return "healthy"
	case PluginDegraded:
		return "degraded"
	case PluginFailed:
		return "failed"
	case PluginShuttingDown:
		return "shutting_down"
	default:
		return "stopped"
	}
}

// DegradedPluginState holds details when a plugin is in degraded mode.
type DegradedPluginState struct {
	HealthyServers []string
	FailedServers  []ServerHealth
}

// FailedPluginState holds the reason for complete failure.
type FailedPluginState struct {
	Reason string
}

// PluginHealthcheck reports the health of a plugin and its servers.
type PluginHealthcheck struct {
	PluginName string
	State      PluginState
	Servers    []ServerHealth
	LastCheck  time.Time
}

// DiscoveryResult holds discovered tools and resources from all healthy servers.
type DiscoveryResult struct {
	Tools     []ToolInfo
	Resources []ResourceInfo
	Partial   bool // true if some servers failed during discovery
}

// ToolInfo describes a tool available through an MCP server.
type ToolInfo struct {
	Name        string
	Description string
	InputSchema map[string]interface{}
}

// ResourceInfo describes a resource available through an MCP server.
type ResourceInfo struct {
	URI         string
	Name        string
	Description string
	MimeType    string
}

// DegradedMode reports which tools are available vs unavailable during degraded operation.
type DegradedMode struct {
	AvailableTools   []string
	UnavailableTools []string
	Reason           string
}

// PluginLifecycle defines the interface for plugin lifecycle management.
type PluginLifecycle interface {
	ValidateConfig(config map[string]interface{}) error
	Healthcheck() PluginHealthcheck
	Discover() DiscoveryResult
	Shutdown() error
}

// PluginRegistry manages a collection of plugins and aggregates their health.
type PluginRegistry struct {
	mu        sync.RWMutex
	plugins   map[string]PluginLifecycle // name -> lifecycle
	serverMap map[string][]ServerHealth  // plugin_name -> servers
	lastCheck time.Time
}

// NewPluginRegistry creates an empty registry.
func NewPluginRegistry() *PluginRegistry {
	return &PluginRegistry{
		plugins:   make(map[string]PluginLifecycle),
		serverMap: make(map[string][]ServerHealth),
	}
}

// Register adds a plugin to the registry.
func (r *PluginRegistry) Register(name string, lifecycle PluginLifecycle) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.plugins[name] = lifecycle
	delete(r.serverMap, name) // clear stale server data
}

// Unregister removes a plugin from the registry.
func (r *PluginRegistry) Unregister(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.plugins, name)
	delete(r.serverMap, name)
}

// ValidateConfig validates configuration for all registered plugins.
func (r *PluginRegistry) ValidateConfig(config map[string]interface{}) error {
	r.mu.RLock()
	plugins := make([]string, 0, len(r.plugins))
	for name := range r.plugins {
		plugins = append(plugins, name)
	}
	r.mu.RUnlock()

	var firstErr error
	for _, name := range plugins {
		lifecycle := r.getPlugin(name)
		if lifecycle == nil {
			continue
		}
		if err := lifecycle.ValidateConfig(config); err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("plugin `%s` failed configuration validation: %w", name, err)
			}
		}
	}

	return firstErr
}

// Healthcheck runs health checks on all plugins and returns aggregated results.
func (r *PluginRegistry) Healthcheck() []PluginHealthcheck {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var results []PluginHealthcheck
	for name := range r.plugins {
		lifecycle := r.getPlugin(name)
		if lifecycle == nil {
			continue
		}
		hc := lifecycle.Healthcheck()
		results = append(results, hc)
	}
	r.lastCheck = time.Now()
	return results
}

// Discover runs discovery on all plugins and aggregates available tools/resources.
func (r *PluginRegistry) Discover() map[string]DiscoveryResult {
	r.mu.RLock()
	defer r.mu.RUnlock()

	results := make(map[string]DiscoveryResult)
	for name := range r.plugins {
		lifecycle := r.getPlugin(name)
		if lifecycle == nil {
			continue
		}
		results[name] = lifecycle.Discover()
	}
	return results
}

// GetHealthcheck returns the healthcheck for a specific plugin.
func (r *PluginRegistry) GetHealthcheck(pluginName string) PluginHealthcheck {
	r.mu.RLock()
	defer r.mu.RUnlock()

	lifecycle := r.getPlugin(pluginName)
	if lifecycle == nil {
		return PluginHealthcheck{
			PluginName: pluginName,
			State:      PluginFailed,
			Servers:    []ServerHealth{},
			LastCheck:  time.Now(),
		}
	}

	hc := lifecycle.Healthcheck()
	r.lastCheck = time.Now()
	return hc
}

// GetDiscovery returns the discovery result for a specific plugin.
func (r *PluginRegistry) GetDiscovery(pluginName string) DiscoveryResult {
	r.mu.RLock()
	defer r.mu.RUnlock()

	lifecycle := r.getPlugin(pluginName)
	if lifecycle == nil {
		return DiscoveryResult{Partial: false}
	}
	return lifecycle.Discover()
}

// Shutdown gracefully shuts down all plugins.
func (r *PluginRegistry) Shutdown() []error {
	r.mu.Lock()
	defer r.mu.Unlock()

	var errs []error
	for name, lifecycle := range r.plugins {
		if err := lifecycle.Shutdown(); err != nil {
			errs = append(errs, fmt.Errorf("shutdown %s: %w", name, err))
		}
		delete(r.plugins, name)
		delete(r.serverMap, name)
	}
	return errs
}

// AggregateServerHealth aggregates server health for a plugin and returns the computed state.
func AggregateServerHealth(servers []ServerHealth) (PluginState, *DegradedPluginState, *FailedPluginState) {
	if len(servers) == 0 {
		return PluginFailed, nil, &FailedPluginState{Reason: "no servers available"}
	}

	var healthyServers []string
	var failedServers []ServerHealth
	hasDegraded := false

	for _, s := range servers {
		switch s.Status {
		case ServerHealthy:
			healthyServers = append(healthyServers, s.ServerName)
		case ServerDegraded:
			healthyServers = append(healthyServers, s.ServerName) // degraded servers are still usable
			hasDegraded = true
		default:
			failedServers = append(failedServers, s)
		}
	}

	if len(failedServers) == 0 && !hasDegraded {
		return PluginHealthy, nil, nil
	}

	if len(healthyServers) == 0 {
		reason := fmt.Sprintf("all %d servers failed", len(failedServers))
		return PluginFailed, nil, &FailedPluginState{Reason: reason}
	}

	state := PluginDegraded
	dps := &DegradedPluginState{
		HealthyServers: healthyServers,
		FailedServers:  failedServers,
	}
	return state, dps, nil
}

// ComputeDegradedMode computes which tools are available vs unavailable.
func ComputeDegradedMode(discovery DiscoveryResult, dps *DegradedPluginState) *DegradedMode {
	if dps == nil || len(dps.FailedServers) == 0 {
		return nil
	}

	available := make([]string, len(discovery.Tools))
	for i, t := range discovery.Tools {
		available[i] = t.Name
	}

	unavailableSet := make(map[string]bool)
	for _, s := range dps.FailedServers {
		for _, cap := range s.Capabilities {
			unavailableSet[cap] = true
		}
	}

	var unavailable []string
	for tool := range unavailableSet {
		unavailable = append(unavailable, tool)
	}

	reason := fmt.Sprintf("%d servers healthy, %d servers failed", len(dps.HealthyServers), len(dps.FailedServers))

	return &DegradedMode{
		AvailableTools:   available,
		UnavailableTools: unavailable,
		Reason:           reason,
	}
}

// LifecycleEvent represents a plugin lifecycle transition.
type LifecycleEvent int

const (
	EventConfigValidated LifecycleEvent = iota
	EventStartupHealthy
	EventStartupDegraded
	EventStartupFailed
	EventShutdown
)

// LifecycleEvent.String returns the string representation used for display and logging.
func (e LifecycleEvent) String() string {
	switch e {
	case EventConfigValidated:
		return "config_validated"
	case EventStartupHealthy:
		return "startup_healthy"
	case EventStartupDegraded:
		return "startup_degraded"
	case EventStartupFailed:
		return "startup_failed"
	default:
		return "shutdown"
	}
}

// PluginEventReporter is called when a plugin lifecycle event occurs.
type PluginEventReporter interface {
	OnPluginEvent(pluginName string, event LifecycleEvent)
	OnServerHealthChange(pluginName string, servers []ServerHealth)
}

// EventReportingRegistry wraps a registry with event reporting.
type EventReportingRegistry struct {
	*PluginRegistry
	reporter PluginEventReporter
}

// NewEventReportingRegistry creates a registry that reports lifecycle events.
func NewEventReportingRegistry(reporter PluginEventReporter) *EventReportingRegistry {
	return &EventReportingRegistry{
		PluginRegistry: NewPluginRegistry(),
		reporter:       reporter,
	}
}

// Register with event reporting.
func (r *EventReportingRegistry) Register(name string, lifecycle PluginLifecycle) {
	r.PluginRegistry.Register(name, lifecycle)
	if r.reporter != nil {
		r.reporter.OnPluginEvent(name, EventConfigValidated)
	}
}

// Healthcheck with server health reporting.
func (r *EventReportingRegistry) Healthcheck() []PluginHealthcheck {
	results := r.PluginRegistry.Healthcheck()
	for _, hc := range results {
		if r.reporter != nil {
			r.reporter.OnServerHealthChange(hc.PluginName, hc.Servers)
		}
	}
	return results
}

// Shutdown with event reporting.
func (r *EventReportingRegistry) Shutdown() []error {
	for name := range r.plugins {
		if r.reporter != nil {
			r.reporter.OnPluginEvent(name, EventShutdown)
		}
	}
	return r.PluginRegistry.Shutdown()
}

// Helper: getPlugin is called with the read lock already held.
func (r *PluginRegistry) getPlugin(name string) PluginLifecycle {
	return r.plugins[name]
}
