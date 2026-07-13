// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Worker trust resolution, prompt delivery, readiness, restart, and completion transitions.
package runtime

import (
	"fmt"
	"strings"
)

// ResolveTrust manually resolves a trust gate.
func (r *WorkerRegistry) ResolveTrust(workerID string) (*Worker, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	worker, ok := r.workers[workerID]
	if !ok {
		return nil, fmt.Errorf("worker not found: %s", workerID)
	}

	if worker.Status != WorkerTrustRequired {
		return nil, fmt.Errorf("worker %s is not waiting on trust; current status: %s",
			workerID, worker.Status.String())
	}

	worker.TrustGateCleared = true
	worker.LastError = nil
	worker.Status = WorkerSpawning
	pushEvent(worker, WorkerEventTrustResolved, WorkerSpawning,
		"trust prompt resolved manually", &WorkerEventPayload{
			Type: "trust_prompt",
			Data: map[string]interface{}{
				"cwd":        worker.CWD,
				"resolution": "manual_approval",
			},
		})

	cp := *worker
	cp.Events = make([]WorkerEvent, len(worker.Events))
	copy(cp.Events, worker.Events)
	return &cp, nil
}

// ObserveEvent logs an arbitrary event for a worker.
func (r *WorkerRegistry) ObserveEvent(workerID string, detail string) (*Worker, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	worker, ok := r.workers[workerID]
	if !ok {
		return nil, fmt.Errorf("worker not found: %s", workerID)
	}

	pushEvent(worker, WorkerEventRunning, worker.Status, detail, nil)

	cp := *worker
	cp.Events = make([]WorkerEvent, len(worker.Events))
	copy(cp.Events, worker.Events)
	return &cp, nil
}

// SendPrompt sends a prompt to the worker.
func (r *WorkerRegistry) SendPrompt(workerID string, prompt *string, taskReceipt *WorkerTaskReceipt) (*Worker, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	worker, ok := r.workers[workerID]
	if !ok {
		return nil, fmt.Errorf("worker not found: %s", workerID)
	}

	if worker.Status != WorkerReadyForPrompt {
		return nil, fmt.Errorf("worker %s is not ready for prompt delivery; current status: %s",
			workerID, worker.Status.String())
	}

	var nextPrompt string
	if prompt != nil && strings.TrimSpace(*prompt) != "" {
		nextPrompt = strings.TrimSpace(*prompt)
	} else if worker.ReplayPrompt != nil {
		nextPrompt = *worker.ReplayPrompt
	} else {
		return nil, fmt.Errorf("worker %s has no prompt to send or replay", workerID)
	}

	worker.PromptDeliveryAttempts++
	worker.PromptInFlight = true
	last := nextPrompt
	worker.LastPrompt = &last
	receipt := cloneWorkerTaskReceipt(taskReceipt)
	if receipt != nil && receipt.Route == nil && worker.Route != nil {
		receipt.Route = cloneWorkerModelRoute(worker.Route)
	}
	worker.ExpectedReceipt = receipt
	worker.ReplayPrompt = nil
	worker.LastError = nil
	worker.Status = WorkerRunning

	payload := &WorkerEventPayload{
		Type: "prompt_delivery",
		Data: map[string]interface{}{
			"prompt_preview": promptPreview(nextPrompt),
		},
	}
	if receipt != nil && receipt.Route != nil {
		payload.Data["route"] = workerRouteEventData(receipt.Route)
	} else if worker.Route != nil {
		payload.Data["route"] = workerRouteEventData(worker.Route)
	}
	pushEvent(worker, WorkerEventRunning, WorkerRunning,
		fmt.Sprintf("prompt dispatched to worker: %s", promptPreview(nextPrompt)), payload)

	cp := *worker
	cp.Events = make([]WorkerEvent, len(worker.Events))
	copy(cp.Events, worker.Events)
	return &cp, nil
}

// AwaitReady returns a snapshot of the worker's readiness state.
func (r *WorkerRegistry) AwaitReady(workerID string) (*WorkerReadySnapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	worker, ok := r.workers[workerID]
	if !ok {
		return nil, fmt.Errorf("worker not found: %s", workerID)
	}

	return &WorkerReadySnapshot{
		WorkerID:          worker.WorkerID,
		Status:            worker.Status,
		Ready:             worker.Status == WorkerReadyForPrompt,
		Blocked:           worker.Status == WorkerTrustRequired || worker.Status == WorkerFailed,
		ReplayPromptReady: worker.ReplayPrompt != nil,
		LastError:         worker.LastError,
		Route:             cloneWorkerModelRoute(worker.Route),
	}, nil
}

// Restart resets a worker to its initial spawning state.
func (r *WorkerRegistry) Restart(workerID string) (*Worker, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	worker, ok := r.workers[workerID]
	if !ok {
		return nil, fmt.Errorf("worker not found: %s", workerID)
	}

	worker.Status = WorkerSpawning
	worker.TrustGateCleared = false
	worker.LastPrompt = nil
	worker.ReplayPrompt = nil
	worker.LastError = nil
	worker.PromptDeliveryAttempts = 0
	worker.PromptInFlight = false

	pushEvent(worker, WorkerEventRestarted, WorkerSpawning, "worker restarted", nil)

	cp := *worker
	cp.Events = make([]WorkerEvent, len(worker.Events))
	copy(cp.Events, worker.Events)
	return &cp, nil
}

// Terminate marks a worker as finished.
func (r *WorkerRegistry) Terminate(workerID string) (*Worker, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	worker, ok := r.workers[workerID]
	if !ok {
		return nil, fmt.Errorf("worker not found: %s", workerID)
	}

	worker.Status = WorkerFinished
	worker.PromptInFlight = false

	pushEvent(worker, WorkerEventFinished, WorkerFinished,
		"worker terminated by control plane", nil)

	cp := *worker
	cp.Events = make([]WorkerEvent, len(worker.Events))
	copy(cp.Events, worker.Events)
	return &cp, nil
}

// ObserveCompletion classifies session completion and transitions the worker.
func (r *WorkerRegistry) ObserveCompletion(workerID string, finishReason string, tokensOutput uint64) (*Worker, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	worker, ok := r.workers[workerID]
	if !ok {
		return nil, fmt.Errorf("worker not found: %s", workerID)
	}

	isProviderFailure := (finishReason == "unknown" && tokensOutput == 0) || finishReason == "error"

	if isProviderFailure {
		var message string
		if finishReason == "unknown" && tokensOutput == 0 {
			message = "session completed with finish='unknown' and zero output — provider degraded or context exhausted"
		} else {
			message = fmt.Sprintf("session failed with finish='%s' — provider error", finishReason)
		}

		worker.LastError = &WorkerFailure{
			Kind:      WorkerFailureProvider,
			Message:   message,
			CreatedAt: timeNowUnixSecs(),
		}
		worker.Status = WorkerFailed
		worker.PromptInFlight = false

		pushEvent(worker, WorkerEventFailed, WorkerFailed,
			"provider failure classified", nil)
	} else {
		worker.Status = WorkerFinished
		worker.PromptInFlight = false
		worker.LastError = nil

		pushEvent(worker, WorkerEventFinished, WorkerFinished,
			fmt.Sprintf("session completed: finish='%s', tokens=%d", finishReason, tokensOutput), nil)
	}

	cp := *worker
	cp.Events = make([]WorkerEvent, len(worker.Events))
	copy(cp.Events, worker.Events)
	return &cp, nil
}

// ObserveStartupTimeout handles startup timeout with evidence classification.
func (r *WorkerRegistry) ObserveStartupTimeout(workerID string, paneCommand string, transportHealthy bool, mcpHealthy bool) (*Worker, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	worker, ok := r.workers[workerID]
	if !ok {
		return nil, fmt.Errorf("worker not found: %s", workerID)
	}

	now := timeNowUnixSecs()
	elapsed := now - worker.CreatedAt
	if elapsed < 0 {
		elapsed = 0
	}

	promptSentAt := int64(0)
	if worker.PromptDeliveryAttempts > 0 {
		promptSentAt = worker.UpdatedAt
	}

	trustDetected := false
	for _, e := range worker.Events {
		if e.Kind == WorkerEventTrustRequired {
			trustDetected = true
			break
		}
	}

	evidence := StartupEvidenceBundle{
		LastLifecycleState:  worker.Status,
		PaneCommand:         paneCommand,
		PromptSentAt:        &promptSentAt,
		PromptAcceptance:    worker.Status == WorkerRunning && !worker.PromptInFlight,
		TrustPromptDetected: trustDetected,
		TransportHealthy:    transportHealthy,
		MCPHealthy:          mcpHealthy,
		ElapsedSeconds:      elapsed,
	}

	classification := classifyStartupFailure(&evidence)

	message := fmt.Sprintf("worker startup stalled after %ds — classified as %s",
		elapsed, classification.String())

	worker.LastError = &WorkerFailure{
		Kind:      WorkerFailureStartupNoEvidence,
		Message:   message,
		CreatedAt: now,
	}
	worker.Status = WorkerFailed
	worker.PromptInFlight = false

	payload := &WorkerEventPayload{
		Type: "startup_no_evidence",
		Data: map[string]interface{}{
			"evidence":       evidence,
			"classification": classification.String(),
		},
	}

	pushEvent(worker, WorkerEventStartupNoEvidence, WorkerFailed,
		fmt.Sprintf("startup timeout with evidence: last_state=%s, trust_detected=%v, prompt_accepted=%v",
			evidence.LastLifecycleState.String(), evidence.TrustPromptDetected, evidence.PromptAcceptance),
		payload)

	cp := *worker
	cp.Events = make([]WorkerEvent, len(worker.Events))
	copy(cp.Events, worker.Events)
	return &cp, nil
}

// classifyStartupFailure down-ranks vague startup failures into specific classes.
func classifyStartupFailure(evidence *StartupEvidenceBundle) StartupFailureClassification {
	if !evidence.TransportHealthy {
		return StartupTransportDead
	}

	if evidence.TrustPromptDetected && evidence.LastLifecycleState == WorkerTrustRequired {
		return StartupTrustRequired
	}

	if evidence.PromptSentAt != nil && !evidence.PromptAcceptance && evidence.LastLifecycleState == WorkerRunning {
		return StartupPromptAcceptanceTimeout
	}

	if evidence.PromptSentAt != nil && !evidence.PromptAcceptance && evidence.ElapsedSeconds > 30 {
		return StartupPromptMisdelivery
	}

	if !evidence.MCPHealthy && evidence.TransportHealthy {
		return StartupWorkerCrashed
	}

	return StartupUnknown
}

// pushEvent appends an event to the worker's history with cap enforcement.
func pushEvent(worker *Worker, kind WorkerEventKind, status WorkerStatus, detail string, payload *WorkerEventPayload) {
	ts := timeNowUnixSecs()
	seq := worker.NextEventSeq
	worker.NextEventSeq++
	worker.UpdatedAt = ts
	worker.Status = status

	if len(worker.Events) >= maxWorkerEvents {
		keep := maxWorkerEvents / 2
		worker.Events = append(worker.Events[:0], worker.Events[keep:]...)
	}

	event := WorkerEvent{
		Seq:       seq,
		Kind:      kind,
		Status:    status,
		Timestamp: ts,
	}
	if detail != "" {
		event.Detail = &detail
	}
	if payload != nil {
		event.Payload = payload
	}

	worker.Events = append(worker.Events, event)
	emitStateFile(worker)
}
