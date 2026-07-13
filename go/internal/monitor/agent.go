// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package monitor

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// AgentConfig controls the opt-in runtime-side monitor reporter.
type AgentConfig struct {
	CoordinatorURL   string
	Token            string
	RuntimeID        string
	Name             string
	Version          string
	Workspace        string
	Labels           map[string]string
	Provider         string
	Model            string
	SnapshotInterval time.Duration
	QueueSize        int
	BackoffInitial   time.Duration
	BackoffMax       time.Duration
	SnapshotProvider func(RuntimeSnapshotPayload) RuntimeSnapshotPayload
}

// Agent streams runtime monitor envelopes to a central coordinator.
type Agent struct {
	cfg           AgentConfig
	started       time.Time
	cpu           processCPUSampler
	cpuMu         sync.Mutex
	sequence      atomic.Uint64
	droppedEvents atomic.Uint64
	events        chan Envelope
}

// NewAgent creates a runtime monitor agent with safe defaults.
func NewAgent(cfg AgentConfig) *Agent {
	if cfg.SnapshotInterval <= 0 {
		cfg.SnapshotInterval = 5 * time.Second
	}
	if cfg.BackoffInitial <= 0 {
		cfg.BackoffInitial = 250 * time.Millisecond
	}
	if cfg.BackoffMax <= 0 {
		cfg.BackoffMax = 30 * time.Second
	}
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = 128
	}
	if strings.TrimSpace(cfg.RuntimeID) == "" {
		host, _ := os.Hostname()
		host = strings.TrimSpace(host)
		if host == "" {
			host = "unknown"
		}
		cfg.RuntimeID = "runtime-" + host
	}
	return &Agent{cfg: cfg, started: time.Now().UTC(), events: make(chan Envelope, cfg.QueueSize)}
}

// Enabled reports whether the agent has the minimum config needed to connect.
func (a *Agent) Enabled() bool {
	if a == nil {
		return false
	}
	return strings.TrimSpace(a.cfg.CoordinatorURL) != "" && strings.TrimSpace(a.cfg.Token) != ""
}

// RecordEvent enqueues a monitor event envelope for best-effort delivery.
// It never blocks runtime work; a full queue drops the event and increments the
// dropped event counter surfaced in runtime snapshots.
func (a *Agent) RecordEvent(messageType string, payload EventPayload) bool {
	if !a.Enabled() {
		return false
	}
	switch messageType {
	case MessageSessionEvent, MessageTurnEvent, MessageToolEvent, MessageDiagnosticEvent:
	default:
		return false
	}
	if payload.Workspace == "" {
		payload.Workspace = a.cfg.Workspace
	}
	if payload.OccurredAt.IsZero() {
		payload.OccurredAt = time.Now().UTC()
	}
	return a.enqueue(a.envelope(messageType, payload))
}

// RecordLog enqueues a runtime log line for best-effort delivery.
func (a *Agent) RecordLog(payload LogPayload) bool {
	if !a.Enabled() {
		return false
	}
	if payload.Workspace == "" {
		payload.Workspace = a.cfg.Workspace
	}
	if payload.OccurredAt.IsZero() {
		payload.OccurredAt = time.Now().UTC()
	}
	return a.enqueue(a.envelope(MessageLogEvent, payload))
}

// DroppedEvents returns the number of monitor events dropped because the
// bounded queue was full.
func (a *Agent) DroppedEvents() uint64 {
	if a == nil {
		return 0
	}
	return a.droppedEvents.Load()
}

// Run connects to the coordinator and streams hello/snapshot/shutdown messages.
// Connection failures are retried with exponential backoff until ctx is done.
func (a *Agent) Run(ctx context.Context) {
	if !a.Enabled() {
		return
	}
	backoff := a.cfg.BackoffInitial
	for ctx.Err() == nil {
		if err := a.runOnce(ctx); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > a.cfg.BackoffMax {
			backoff = a.cfg.BackoffMax
		}
	}
}

// Agent.runOnce implements the run once operation for the Agent receiver.
func (a *Agent) runOnce(ctx context.Context) error {
	header := http.Header{"Authorization": []string{"Bearer " + a.cfg.Token}}
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, a.cfg.CoordinatorURL, header)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.WriteJSON(a.helloEnvelope()); err != nil {
		return err
	}
	ticker := time.NewTicker(a.cfg.SnapshotInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = conn.WriteJSON(a.shutdownEnvelope())
			return nil
		case env := <-a.events:
			if err := conn.WriteJSON(env); err != nil {
				return err
			}
		case <-ticker.C:
			if err := conn.WriteJSON(a.snapshotEnvelope()); err != nil {
				return err
			}
		}
	}
}

// Agent.helloEnvelope implements the hello envelope operation for the Agent receiver.
func (a *Agent) helloEnvelope() Envelope {
	host, _ := os.Hostname()
	return a.envelope(MessageRuntimeHello, RuntimeHelloPayload{
		Name:         a.cfg.Name,
		Version:      a.cfg.Version,
		Host:         host,
		Workspace:    a.cfg.Workspace,
		Labels:       a.cfg.Labels,
		Capabilities: []string{"runtime_snapshot", "events", "logs"},
	})
}

// Agent.snapshotEnvelope implements the snapshot envelope operation for the Agent receiver.
func (a *Agent) snapshotEnvelope() Envelope {
	var mem goruntime.MemStats
	goruntime.ReadMemStats(&mem)
	pauseNS := uint64(0)
	if mem.NumGC > 0 {
		pauseNS = mem.PauseNs[(mem.NumGC+255)%256]
	}
	snapshot := RuntimeSnapshotPayload{
		MemoryBytes:          mem.Alloc,
		CPUPercent:           a.cpuPercent(),
		HeapAllocBytes:       mem.HeapAlloc,
		HeapSysBytes:         mem.HeapSys,
		HeapObjects:          mem.HeapObjects,
		GCCycles:             mem.NumGC,
		LastGCPauseNS:        pauseNS,
		Goroutines:           goruntime.NumGoroutine(),
		UptimeSeconds:        int64(time.Since(a.started).Seconds()),
		DroppedMonitorEvents: a.DroppedEvents(),
		Provider:             a.cfg.Provider,
		Model:                a.cfg.Model,
	}
	if a.cfg.SnapshotProvider != nil {
		snapshot = a.cfg.SnapshotProvider(snapshot)
	}
	return a.envelope(MessageRuntimeSnapshot, snapshot)
}

// Agent.cpuPercent implements the cpu percent operation for the Agent receiver.
func (a *Agent) cpuPercent() float64 {
	if a == nil {
		return 0
	}
	a.cpuMu.Lock()
	defer a.cpuMu.Unlock()
	return a.cpu.Percent()
}

// Agent.shutdownEnvelope implements the shutdown envelope operation for the Agent receiver.
func (a *Agent) shutdownEnvelope() Envelope {
	return a.envelope(MessageRuntimeShutdown, EventPayload{Kind: "shutdown", Message: "runtime monitor agent stopped", OccurredAt: time.Now().UTC()})
}

// Agent.envelope implements the envelope operation for the Agent receiver.
func (a *Agent) envelope(kind string, payload any) Envelope {
	raw, _ := json.Marshal(payload)
	return Envelope{
		Version:   ProtocolVersion,
		RuntimeID: a.cfg.RuntimeID,
		Sequence:  a.sequence.Add(1),
		SentAt:    time.Now().UTC(),
		Type:      kind,
		Payload:   raw,
	}
}

// Agent.enqueue implements the enqueue operation for the Agent receiver.
func (a *Agent) enqueue(env Envelope) bool {
	if a == nil || a.events == nil {
		return false
	}
	select {
	case a.events <- env:
		return true
	default:
		a.droppedEvents.Add(1)
		return false
	}
}
