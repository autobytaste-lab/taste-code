// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Worker lifecycle types, registry construction, creation, and terminal observation.
package runtime

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// WorkerStatus represents the lifecycle state of a worker.
type WorkerStatus int

const (
	WorkerSpawning WorkerStatus = iota
	WorkerTrustRequired
	WorkerReadyForPrompt
	WorkerRunning
	WorkerFinished
	WorkerFailed
)

// WorkerStatus.String returns the string representation used for display and logging.
func (s WorkerStatus) String() string {
	switch s {
	case WorkerSpawning:
		return "spawning"
	case WorkerTrustRequired:
		return "trust_required"
	case WorkerReadyForPrompt:
		return "ready_for_prompt"
	case WorkerRunning:
		return "running"
	case WorkerFinished:
		return "finished"
	case WorkerFailed:
		return "failed"
	default:
		return fmt.Sprintf("worker_status(%d)", s)
	}
}

// WorkerStatus.MarshalJSON marshals json for the WorkerStatus receiver.
func (s WorkerStatus) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.String())
}

// WorkerFailureKind categorizes the type of worker failure.
type WorkerFailureKind int

const (
	WorkerFailureTrustGate WorkerFailureKind = iota
	WorkerFailurePromptDelivery
	WorkerFailureProtocol
	WorkerFailureProvider
	WorkerFailureStartupNoEvidence
)

// WorkerFailureKind.String returns the string representation used for display and logging.
func (k WorkerFailureKind) String() string {
	switch k {
	case WorkerFailureTrustGate:
		return "trust_gate"
	case WorkerFailurePromptDelivery:
		return "prompt_delivery"
	case WorkerFailureProtocol:
		return "protocol"
	case WorkerFailureProvider:
		return "provider"
	case WorkerFailureStartupNoEvidence:
		return "startup_no_evidence"
	default:
		return fmt.Sprintf("failure_kind(%d)", k)
	}
}

// WorkerFailureKind.MarshalJSON marshals json for the WorkerFailureKind receiver.
func (k WorkerFailureKind) MarshalJSON() ([]byte, error) {
	return json.Marshal(k.String())
}

// WorkerEventKind identifies the type of worker event.
type WorkerEventKind int

const (
	WorkerEventSpawning WorkerEventKind = iota
	WorkerEventTrustRequired
	WorkerEventTrustResolved
	WorkerEventReadyForPrompt
	WorkerEventPromptMisdelivery
	WorkerEventPromptReplayArmed
	WorkerEventRunning
	WorkerEventRestarted
	WorkerEventFinished
	WorkerEventFailed
	WorkerEventStartupNoEvidence
)

// WorkerEventKind.String returns the string representation used for display and logging.
func (k WorkerEventKind) String() string {
	switch k {
	case WorkerEventSpawning:
		return "spawning"
	case WorkerEventTrustRequired:
		return "trust_required"
	case WorkerEventTrustResolved:
		return "trust_resolved"
	case WorkerEventReadyForPrompt:
		return "ready_for_prompt"
	case WorkerEventPromptMisdelivery:
		return "prompt_misdelivery"
	case WorkerEventPromptReplayArmed:
		return "prompt_replay_armed"
	case WorkerEventRunning:
		return "running"
	case WorkerEventRestarted:
		return "restarted"
	case WorkerEventFinished:
		return "finished"
	case WorkerEventFailed:
		return "failed"
	case WorkerEventStartupNoEvidence:
		return "startup_no_evidence"
	default:
		return fmt.Sprintf("event_kind(%d)", k)
	}
}

// WorkerEventKind.MarshalJSON marshals json for the WorkerEventKind receiver.
func (k WorkerEventKind) MarshalJSON() ([]byte, error) {
	return json.Marshal(k.String())
}

// WorkerTrustResolution indicates how a trust prompt was resolved.
type WorkerTrustResolution int

const (
	WorkerTrustAutoAllowlisted WorkerTrustResolution = iota
	WorkerTrustManualApproval
)

// WorkerTrustResolution.String returns the string representation used for display and logging.
func (r WorkerTrustResolution) String() string {
	switch r {
	case WorkerTrustAutoAllowlisted:
		return "auto_allowlisted"
	case WorkerTrustManualApproval:
		return "manual_approval"
	default:
		return fmt.Sprintf("trust_resolution(%d)", r)
	}
}

// WorkerTrustResolution.MarshalJSON marshals json for the WorkerTrustResolution receiver.
func (r WorkerTrustResolution) MarshalJSON() ([]byte, error) {
	return json.Marshal(r.String())
}

// WorkerPromptTarget indicates where a prompt was delivered.
type WorkerPromptTarget int

const (
	WorkerPromptShell WorkerPromptTarget = iota
	WorkerPromptWrongTarget
	WorkerPromptWrongTask
	WorkerPromptUnknown
)

// WorkerPromptTarget.String returns the string representation used for display and logging.
func (t WorkerPromptTarget) String() string {
	switch t {
	case WorkerPromptShell:
		return "shell"
	case WorkerPromptWrongTarget:
		return "wrong_target"
	case WorkerPromptWrongTask:
		return "wrong_task"
	case WorkerPromptUnknown:
		return "unknown"
	default:
		return fmt.Sprintf("prompt_target(%d)", t)
	}
}

// WorkerPromptTarget.MarshalJSON marshals json for the WorkerPromptTarget receiver.
func (t WorkerPromptTarget) MarshalJSON() ([]byte, error) {
	return json.Marshal(t.String())
}

// StartupFailureClassification categorizes startup failures.
type StartupFailureClassification int

const (
	StartupTrustRequired StartupFailureClassification = iota
	StartupPromptMisdelivery
	StartupPromptAcceptanceTimeout
	StartupTransportDead
	StartupWorkerCrashed
	StartupUnknown
)

// StartupFailureClassification.String returns the string representation used for display and logging.
func (c StartupFailureClassification) String() string {
	switch c {
	case StartupTrustRequired:
		return "trust_required"
	case StartupPromptMisdelivery:
		return "prompt_misdelivery"
	case StartupPromptAcceptanceTimeout:
		return "prompt_acceptance_timeout"
	case StartupTransportDead:
		return "transport_dead"
	case StartupWorkerCrashed:
		return "worker_crashed"
	case StartupUnknown:
		return "unknown"
	default:
		return fmt.Sprintf("startup_classification(%d)", c)
	}
}

// StartupFailureClassification.MarshalJSON marshals json for the StartupFailureClassification
// receiver.
func (c StartupFailureClassification) MarshalJSON() ([]byte, error) {
	return json.Marshal(c.String())
}

// WorkerFailure represents a failure that occurred on a worker.
type WorkerFailure struct {
	Kind      WorkerFailureKind `json:"kind"`
	Message   string            `json:"message"`
	CreatedAt int64             `json:"created_at"`
}

// StartupEvidenceBundle collects evidence when worker startup times out.
type StartupEvidenceBundle struct {
	LastLifecycleState  WorkerStatus `json:"last_lifecycle_state"`
	PaneCommand         string       `json:"pane_command"`
	PromptSentAt        *int64       `json:"prompt_sent_at,omitempty"`
	PromptAcceptance    bool         `json:"prompt_acceptance_state"`
	TrustPromptDetected bool         `json:"trust_prompt_detected"`
	TransportHealthy    bool         `json:"transport_healthy"`
	MCPHealthy          bool         `json:"mcp_healthy"`
	ElapsedSeconds      int64        `json:"elapsed_seconds"`
}

// WorkerTaskReceipt carries task metadata for prompt delivery validation.
type WorkerTaskReceipt struct {
	Repo              string            `json:"repo"`
	TaskKind          string            `json:"task_kind"`
	SourceSurface     string            `json:"source_surface"`
	ExpectedArtifacts []string          `json:"expected_artifacts,omitempty"`
	ObjectivePreview  string            `json:"objective_preview"`
	Route             *WorkerModelRoute `json:"route,omitempty"`
}

// WorkerModelRoute records the model selected for a worker-backed task.
type WorkerModelRoute struct {
	Responsibility        *string  `json:"responsibility,omitempty"`
	Privacy               *string  `json:"privacy,omitempty"`
	ModelEntryID          *string  `json:"model_entry_id,omitempty"`
	SelectedBy            *string  `json:"selected_by,omitempty"`
	SelectionReason       *string  `json:"selection_reason,omitempty"`
	Provider              *string  `json:"provider,omitempty"`
	Model                 *string  `json:"model,omitempty"`
	BaseURL               *string  `json:"base_url,omitempty"`
	RequiredCapabilities  []string `json:"required_capabilities,omitempty"`
	PreferredCapabilities []string `json:"preferred_capabilities,omitempty"`
	Capabilities          []string `json:"capabilities,omitempty"`
	FallbackChain         []string `json:"fallback_chain,omitempty"`
}

// WorkerEventPayload is the union type for worker event payloads.
type WorkerEventPayload struct {
	Type string                 `json:"type"`
	Data map[string]interface{} `json:"data,omitempty"`
}

// MarshalJSON implements custom JSON marshaling for tagged unions.
func (p WorkerEventPayload) MarshalJSON() ([]byte, error) {
	type Alias WorkerEventPayload
	b, err := json.Marshal(Alias(p))
	if err != nil {
		return nil, err
	}
	// Add the type tag at the top level
	var raw map[string]interface{}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	raw["type"] = p.Type
	return json.Marshal(raw)
}

// UnmarshalJSON implements custom JSON unmarshaling for tagged unions.
func (p *WorkerEventPayload) UnmarshalJSON(data []byte) error {
	var raw struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data,omitempty"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	p.Type = raw.Type
	if raw.Data != nil {
		var m map[string]interface{}
		if err := json.Unmarshal(raw.Data, &m); err != nil {
			return err
		}
		p.Data = m
	}
	return nil
}

// WorkerEvent represents a state transition event for a worker.
type WorkerEvent struct {
	Seq       uint64              `json:"seq"`
	Kind      WorkerEventKind     `json:"kind"`
	Status    WorkerStatus        `json:"status"`
	Detail    *string             `json:"detail,omitempty"`
	Payload   *WorkerEventPayload `json:"payload,omitempty"`
	Timestamp int64               `json:"timestamp"`
}

// Worker represents a worker's current state and event history.
type Worker struct {
	WorkerID                     string             `json:"worker_id"`
	CWD                          string             `json:"cwd"`
	Status                       WorkerStatus       `json:"status"`
	TrustAutoResolve             bool               `json:"trust_auto_resolve"`
	TrustGateCleared             bool               `json:"trust_gate_cleared"`
	AutoRecoverPromptMisdelivery bool               `json:"auto_recover_prompt_misdelivery"`
	PromptDeliveryAttempts       uint32             `json:"prompt_delivery_attempts"`
	PromptInFlight               bool               `json:"prompt_in_flight"`
	LastPrompt                   *string            `json:"last_prompt,omitempty"`
	ExpectedReceipt              *WorkerTaskReceipt `json:"expected_receipt,omitempty"`
	Route                        *WorkerModelRoute  `json:"route,omitempty"`
	ReplayPrompt                 *string            `json:"replay_prompt,omitempty"`
	LastError                    *WorkerFailure     `json:"last_error,omitempty"`
	CreatedAt                    int64              `json:"created_at"`
	UpdatedAt                    int64              `json:"updated_at"`
	NextEventSeq                 uint64             `json:"next_event_seq"`
	Events                       []WorkerEvent      `json:"events"`
}

// WorkerReadySnapshot captures the ready state of a worker.
type WorkerReadySnapshot struct {
	WorkerID          string            `json:"worker_id"`
	Status            WorkerStatus      `json:"status"`
	Ready             bool              `json:"ready"`
	Blocked           bool              `json:"blocked"`
	ReplayPromptReady bool              `json:"replay_prompt_ready"`
	LastError         *WorkerFailure    `json:"last_error,omitempty"`
	Route             *WorkerModelRoute `json:"route,omitempty"`
}

// StateSnapshot is written to disk for external observability.
type StateSnapshot struct {
	WorkerID           string            `json:"worker_id"`
	Status             WorkerStatus      `json:"status"`
	IsReady            bool              `json:"is_ready"`
	TrustGateCleared   bool              `json:"trust_gate_cleared"`
	PromptInFlight     bool              `json:"prompt_in_flight"`
	Route              *WorkerModelRoute `json:"route,omitempty"`
	LastEvent          *WorkerEvent      `json:"last_event,omitempty"`
	UpdatedAt          int64             `json:"updated_at"`
	SecondsSinceUpdate int64             `json:"seconds_since_update"`
}

const maxWorkerEvents = 256

// WorkerRegistry manages worker lifecycle and state.
type WorkerRegistry struct {
	mu      sync.Mutex
	workers map[string]*Worker
	counter uint64
}

// NewWorkerRegistry creates a new worker registry.
func NewWorkerRegistry() *WorkerRegistry {
	return &WorkerRegistry{
		workers: make(map[string]*Worker),
	}
}

var defaultWorkerRegistry = NewWorkerRegistry()

// cloneWorker implements the clone worker operation.
func cloneWorker(worker *Worker) Worker {
	if worker == nil {
		return Worker{}
	}
	cp := *worker
	cp.ExpectedReceipt = cloneWorkerTaskReceipt(worker.ExpectedReceipt)
	cp.Route = cloneWorkerModelRoute(worker.Route)
	cp.Events = make([]WorkerEvent, len(worker.Events))
	copy(cp.Events, worker.Events)
	return cp
}

// cloneWorkerTaskReceipt implements the clone worker task receipt operation.
func cloneWorkerTaskReceipt(receipt *WorkerTaskReceipt) *WorkerTaskReceipt {
	if receipt == nil {
		return nil
	}
	cp := *receipt
	cp.ExpectedArtifacts = append([]string(nil), receipt.ExpectedArtifacts...)
	cp.Route = cloneWorkerModelRoute(receipt.Route)
	return &cp
}

// cloneWorkerModelRoute implements the clone worker model route operation.
func cloneWorkerModelRoute(route *WorkerModelRoute) *WorkerModelRoute {
	if route == nil {
		return nil
	}
	cp := *route
	cp.RequiredCapabilities = append([]string(nil), route.RequiredCapabilities...)
	cp.PreferredCapabilities = append([]string(nil), route.PreferredCapabilities...)
	cp.Capabilities = append([]string(nil), route.Capabilities...)
	cp.FallbackChain = append([]string(nil), route.FallbackChain...)
	return &cp
}

// workerRouteEventData implements the worker route event data operation.
func workerRouteEventData(route *WorkerModelRoute) map[string]interface{} {
	data := map[string]interface{}{}
	addString := func(key string, value *string) {
		if value != nil && strings.TrimSpace(*value) != "" {
			data[key] = strings.TrimSpace(*value)
		}
	}
	addString("responsibility", route.Responsibility)
	addString("privacy", route.Privacy)
	addString("model_entry_id", route.ModelEntryID)
	addString("selected_by", route.SelectedBy)
	addString("selection_reason", route.SelectionReason)
	addString("provider", route.Provider)
	addString("model", route.Model)
	addString("base_url", route.BaseURL)
	if len(route.RequiredCapabilities) > 0 {
		data["required_capabilities"] = append([]string(nil), route.RequiredCapabilities...)
	}
	if len(route.PreferredCapabilities) > 0 {
		data["preferred_capabilities"] = append([]string(nil), route.PreferredCapabilities...)
	}
	if len(route.Capabilities) > 0 {
		data["capabilities"] = append([]string(nil), route.Capabilities...)
	}
	if len(route.FallbackChain) > 0 {
		data["fallback_chain"] = append([]string(nil), route.FallbackChain...)
	}
	return data
}

// Create creates a new worker with the given working directory and trusted roots.
func (r *WorkerRegistry) Create(cwd string, trustedRoots []string, autoRecoverPromptMisdelivery bool) Worker {
	return r.CreateWithRoute(cwd, trustedRoots, autoRecoverPromptMisdelivery, nil)
}

// CreateWithRoute creates a new worker and preserves model route metadata for observability.
func (r *WorkerRegistry) CreateWithRoute(cwd string, trustedRoots []string, autoRecoverPromptMisdelivery bool, route *WorkerModelRoute) Worker {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.counter++
	ts := timeNowUnixSecs()
	workerID := fmt.Sprintf("worker_%08x_%d", ts, r.counter)

	trustAutoResolve := false
	for _, root := range trustedRoots {
		if pathMatchesAllowlist(cwd, root) {
			trustAutoResolve = true
			break
		}
	}

	worker := &Worker{
		WorkerID:                     workerID,
		CWD:                          cwd,
		Status:                       WorkerSpawning,
		TrustAutoResolve:             trustAutoResolve,
		TrustGateCleared:             false,
		AutoRecoverPromptMisdelivery: autoRecoverPromptMisdelivery,
		PromptDeliveryAttempts:       0,
		PromptInFlight:               false,
		Route:                        cloneWorkerModelRoute(route),
		CreatedAt:                    ts,
		UpdatedAt:                    ts,
		NextEventSeq:                 1,
	}

	var payload *WorkerEventPayload
	if worker.Route != nil {
		payload = &WorkerEventPayload{Type: "model_route", Data: workerRouteEventData(worker.Route)}
	}
	pushEvent(worker, WorkerEventSpawning, WorkerSpawning, "worker created", payload)
	r.workers[workerID] = worker
	return cloneWorker(worker)
}

// Get retrieves a worker by ID.
func (r *WorkerRegistry) Get(workerID string) (*Worker, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	w, ok := r.workers[workerID]
	if !ok {
		return nil, fmt.Errorf("worker not found: %s", workerID)
	}
	cp := cloneWorker(w)
	return &cp, nil
}

// Observe feeds terminal output to the worker for state detection.
func (r *WorkerRegistry) Observe(workerID string, screenText string) (*Worker, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	worker, ok := r.workers[workerID]
	if !ok {
		return nil, fmt.Errorf("worker not found: %s", workerID)
	}

	lowered := strings.ToLower(screenText)

	// Check for trust prompt
	if !worker.TrustGateCleared && detectTrustPrompt(lowered) {
		worker.Status = WorkerTrustRequired
		worker.LastError = &WorkerFailure{
			Kind:      WorkerFailureTrustGate,
			Message:   "worker boot blocked on trust prompt",
			CreatedAt: timeNowUnixSecs(),
		}
		pushEvent(worker, WorkerEventTrustRequired, WorkerTrustRequired,
			"trust prompt detected", &WorkerEventPayload{
				Type: "trust_prompt",
				Data: map[string]interface{}{"cwd": worker.CWD},
			})

		if worker.TrustAutoResolve {
			worker.TrustGateCleared = true
			worker.LastError = nil
			worker.Status = WorkerSpawning
			pushEvent(worker, WorkerEventTrustResolved, WorkerSpawning,
				"allowlisted repo auto-resolved trust prompt", &WorkerEventPayload{
					Type: "trust_prompt",
					Data: map[string]interface{}{
						"cwd":        worker.CWD,
						"resolution": "auto_allowlisted",
					},
				})
		} else {
			cp := *worker
			cp.Events = make([]WorkerEvent, len(worker.Events))
			copy(cp.Events, worker.Events)
			return &cp, nil
		}
	}

	// Check for prompt misdelivery
	if worker.PromptInFlight && worker.LastPrompt != nil {
		if observation := detectPromptMisdelivery(
			screenText, lowered, *worker.LastPrompt, worker.CWD, worker.ExpectedReceipt,
		); observation != nil {
			promptPreview := promptPreview(*worker.LastPrompt)
			message := misdeliveryMessage(observation.target, promptPreview, worker.CWD)

			worker.LastError = &WorkerFailure{
				Kind:      WorkerFailurePromptDelivery,
				Message:   message,
				CreatedAt: timeNowUnixSecs(),
			}
			worker.PromptInFlight = false

			payload := &WorkerEventPayload{
				Type: "prompt_delivery",
				Data: map[string]interface{}{
					"prompt_preview":  promptPreview,
					"observed_target": observation.target.String(),
					"recovery_armed":  false,
				},
			}
			if observation.observedCWD != "" {
				payload.Data["observed_cwd"] = observation.observedCWD
			}
			if observation.observedPromptPreview != "" {
				payload.Data["observed_prompt_preview"] = observation.observedPromptPreview
			}

			pushEvent(worker, WorkerEventPromptMisdelivery, WorkerFailed,
				promptMisdeliveryDetail(observation.target), payload)

			if worker.AutoRecoverPromptMisdelivery {
				replay := *worker.LastPrompt
				worker.ReplayPrompt = &replay
				worker.Status = WorkerReadyForPrompt
				payload.Data["recovery_armed"] = true
				pushEvent(worker, WorkerEventPromptReplayArmed, WorkerReadyForPrompt,
					"prompt replay armed after prompt misdelivery", payload)
			} else {
				worker.Status = WorkerFailed
			}

			cp := *worker
			cp.Events = make([]WorkerEvent, len(worker.Events))
			copy(cp.Events, worker.Events)
			return &cp, nil
		}
	}

	// Check for running cue
	if detectRunningCue(lowered) && worker.PromptInFlight {
		worker.PromptInFlight = false
		worker.Status = WorkerRunning
		worker.LastError = nil
	}

	// Check for ready state
	if detectReadyForPrompt(screenText, lowered) && worker.Status != WorkerReadyForPrompt {
		worker.Status = WorkerReadyForPrompt
		worker.PromptInFlight = false
		if worker.LastError != nil && worker.LastError.Kind == WorkerFailureTrustGate {
			worker.LastError = nil
		}
		pushEvent(worker, WorkerEventReadyForPrompt, WorkerReadyForPrompt,
			"worker is ready for prompt delivery", nil)
	}

	cp := *worker
	cp.Events = make([]WorkerEvent, len(worker.Events))
	copy(cp.Events, worker.Events)
	return &cp, nil
}
