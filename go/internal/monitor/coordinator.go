// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package monitor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/pprof"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type CoordinatorConfig struct {
	Store           *Store
	AdminToken      string
	MaxPayloadBytes int
	EnablePprof     bool
}

type Coordinator struct {
	store           *Store
	adminToken      string
	maxPayloadBytes int
	enablePprof     bool
	mu              sync.Mutex
	latest          map[string]RuntimeRecord
	upgrader        websocket.Upgrader
}

// NewCoordinator constructs and returns coordinator.
func NewCoordinator(cfg CoordinatorConfig) *Coordinator {
	maxPayload := cfg.MaxPayloadBytes
	if maxPayload <= 0 {
		maxPayload = 1024 * 1024
	}
	return &Coordinator{
		store:           cfg.Store,
		adminToken:      strings.TrimSpace(cfg.AdminToken),
		maxPayloadBytes: maxPayload,
		enablePprof:     cfg.EnablePprof,
		latest:          map[string]RuntimeRecord{},
		upgrader:        websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }},
	}
}

// Coordinator.ServeHTTP handles an HTTP request and writes the corresponding response.
func (c *Coordinator) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !c.authorized(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch {
	case r.URL.Path == "/admin/monitor":
		c.handleDashboard(w, r)
	case r.URL.Path == "/admin/monitor/v1/runtime-stream":
		c.handleRuntimeStream(w, r)
	case r.URL.Path == "/admin/monitor/v1/runtimes":
		c.handleRuntimes(w, r)
	case strings.HasPrefix(r.URL.Path, "/admin/monitor/v1/runtimes/"):
		c.handleRuntimeDetail(w, r)
	case r.URL.Path == "/admin/monitor/v1/events" || r.URL.Path == "/admin/monitor/v1/diagnostics" || r.URL.Path == "/admin/monitor/v1/logs":
		c.handleEvents(w, r)
	case r.URL.Path == "/admin/monitor/metrics":
		c.handleMetrics(w, r)
	case c.enablePprof && (r.URL.Path == "/admin/monitor/debug/pprof" || strings.HasPrefix(r.URL.Path, "/admin/monitor/debug/pprof/")):
		c.handlePprof(w, r)
	default:
		http.NotFound(w, r)
	}
}

// Coordinator.authorized implements the authorized operation for the Coordinator receiver.
func (c *Coordinator) authorized(r *http.Request) bool {
	if c.adminToken == "" {
		return false
	}
	return strings.TrimSpace(r.Header.Get("Authorization")) == "Bearer "+c.adminToken
}

// Coordinator.handleRuntimeStream implements the handle runtime stream operation for the
// Coordinator receiver.
func (c *Coordinator) handleRuntimeStream(w http.ResponseWriter, r *http.Request) {
	conn, err := c.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	for {
		var env Envelope
		if err := conn.ReadJSON(&env); err != nil {
			return
		}
		if err := c.handleEnvelope(env); err != nil {
			_ = conn.WriteJSON(map[string]string{"status": "error", "error": err.Error()})
			continue
		}
		_ = conn.WriteJSON(map[string]string{"status": "ok"})
	}
}

// Coordinator.handleEnvelope implements the handle envelope operation for the Coordinator receiver.
func (c *Coordinator) handleEnvelope(env Envelope) error {
	if c == nil || c.store == nil {
		return fmt.Errorf("monitor store is required")
	}
	if err := env.Validate(c.maxPayloadBytes); err != nil {
		return err
	}
	env = redactMonitorEnvelopePayload(env)
	now := time.Now().UTC()
	switch env.Type {
	case MessageRuntimeHello:
		var payload RuntimeHelloPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil {
			return fmt.Errorf("decode runtime_hello: %w", err)
		}
		if err := c.store.UpsertRuntime(env.RuntimeID, payload, now); err != nil {
			return err
		}
		if err := c.store.MarkRuntimeStatus(env.RuntimeID, RuntimeStatusOnline, now); err != nil {
			return err
		}
	case MessageRuntimeSnapshot:
		var payload RuntimeSnapshotPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil {
			return fmt.Errorf("decode runtime_snapshot: %w", err)
		}
		if err := c.store.RecordSnapshot(env.RuntimeID, payload, now); err != nil {
			return err
		}
	case MessageSessionEvent, MessageTurnEvent, MessageToolEvent, MessageDiagnosticEvent, MessageLogEvent, MessageRuntimeShutdown:
		if err := c.store.RecordEvent(env); err != nil {
			return err
		}
		if env.Type == MessageRuntimeShutdown {
			_ = c.store.MarkRuntimeStatus(env.RuntimeID, RuntimeStatusOffline, now)
		}
	}
	if rec, err := c.store.GetRuntime(env.RuntimeID); err == nil && rec != nil {
		c.mu.Lock()
		c.latest[env.RuntimeID] = *rec
		c.mu.Unlock()
	}
	return nil
}

// Coordinator.handleRuntimes implements the handle runtimes operation for the Coordinator receiver.
func (c *Coordinator) handleRuntimes(w http.ResponseWriter, r *http.Request) {
	runtimes, err := c.store.ListRuntimes()
	writeJSONOrError(w, map[string]any{"runtimes": runtimes}, err)
}

// Coordinator.handleRuntimeDetail implements the handle runtime detail operation for the
// Coordinator receiver.
func (c *Coordinator) handleRuntimeDetail(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/admin/monitor/v1/runtimes/")
	rec, err := c.store.GetRuntime(id)
	if err != nil {
		writeJSONOrError(w, nil, err)
		return
	}
	if rec == nil {
		http.NotFound(w, r)
		return
	}
	writeJSONOrError(w, rec, nil)
}

// Coordinator.handleEvents implements the handle events operation for the Coordinator receiver.
func (c *Coordinator) handleEvents(w http.ResponseWriter, r *http.Request) {
	filter := EventFilter{RuntimeID: r.URL.Query().Get("runtime_id"), Type: r.URL.Query().Get("type"), Limit: 100}
	if r.URL.Path == "/admin/monitor/v1/diagnostics" {
		filter.Type = MessageDiagnosticEvent
	}
	if r.URL.Path == "/admin/monitor/v1/logs" {
		filter.Type = MessageLogEvent
	}
	events, err := c.store.ListEvents(filter)
	writeJSONOrError(w, map[string]any{"events": events}, err)
}

// Coordinator.handleMetrics implements the handle metrics operation for the Coordinator receiver.
func (c *Coordinator) handleMetrics(w http.ResponseWriter, r *http.Request) {
	runtimes, err := c.store.ListRuntimes()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	counts, err := c.store.CountEventsByRuntimeType()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	kindCounts, err := c.store.CountEventsByRuntimeTypeKind()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	durations, err := c.store.ListEventDurationMeasurements()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	tokenUsage, err := c.store.SumLLMTokenUsage()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	WritePrometheusMetrics(w, runtimes, counts, kindCounts, durations, tokenUsage)
}

// Coordinator.handlePprof implements the handle pprof operation for the Coordinator receiver.
func (c *Coordinator) handlePprof(w http.ResponseWriter, r *http.Request) {
	suffix := strings.TrimPrefix(r.URL.Path, "/admin/monitor/debug/pprof")
	switch suffix {
	case "", "/":
		pprof.Index(w, r)
	case "/cmdline":
		pprof.Cmdline(w, r)
	case "/profile":
		pprof.Profile(w, r)
	case "/symbol":
		pprof.Symbol(w, r)
	case "/trace":
		pprof.Trace(w, r)
	default:
		pprof.Handler(strings.TrimPrefix(suffix, "/")).ServeHTTP(w, r)
	}
}

// writeJSONOrError implements the write json or error operation.
func writeJSONOrError(w http.ResponseWriter, value any, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
