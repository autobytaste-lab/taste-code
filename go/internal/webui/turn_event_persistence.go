// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/turnstream"
)

type persistentTurnScope struct {
	WorkspaceID               string
	SessionID                 string
	TurnID                    string
	AuthorizedModelProducerID string
}

type persistentTurnEventSink struct {
	mu       sync.Mutex
	store    *turnstream.Store
	scope    persistentTurnScope
	modelSeq uint64
	lifeSeq  uint64
	views    turnstream.TurnViews
}

func newPersistentTurnEventSink(store *turnstream.Store, scope persistentTurnScope) *persistentTurnEventSink {
	return &persistentTurnEventSink{
		store: store,
		scope: scope,
		views: turnstream.TurnViews{
			Assistants: map[string]turnstream.AssistantView{},
			Tools:      map[string]turnstream.ToolView{},
		},
	}
}

func (s *persistentTurnEventSink) Publish(event streamEvent) []streamEvent {
	if s == nil || s.store == nil || !s.store.Available() {
		return nil
	}
	canonical, ok := s.canonicalEvent(event)
	if !ok {
		return nil
	}
	if err := s.store.Append(canonical); err != nil {
		return []streamEvent{{Type: "error", Error: fmt.Sprintf("persist turn event: %v", err)}}
	}
	s.mu.Lock()
	views, invalidations, err := s.materializeEventLocked(canonical)
	s.mu.Unlock()
	if err != nil {
		return []streamEvent{{Type: "error", Error: fmt.Sprintf("materialize turn event: %v", err)}}
	}
	if err := s.store.SaveTurnViews(views); err != nil {
		return []streamEvent{{Type: "error", Error: fmt.Sprintf("save turn view: %v", err)}}
	}
	out := make([]streamEvent, 0, len(invalidations))
	for _, invalidation := range invalidations {
		out = append(out, streamEvent{
			Type:                  invalidation.Type,
			ChatID:                invalidation.SessionID,
			TurnID:                invalidation.TurnID,
			View:                  invalidation.View,
			ViewVersion:           invalidation.Version,
			AssistantMessageID:    invalidation.AssistantMessageID,
			DerivedThroughEventID: invalidation.DerivedThroughEventID,
		})
	}
	return out
}

func (s *persistentTurnEventSink) materializeEventLocked(event turnstream.Event) (turnstream.TurnViews, []turnstream.ViewInvalidation, error) {
	if err := event.Validate(); err != nil {
		s.views.Errors = append(s.views.Errors, turnstream.ProjectionError{EventID: event.EventID, Type: "validation", Message: err.Error()})
		return s.views, nil, nil
	}
	s.views.Turn.WorkspaceID = event.WorkspaceID
	s.views.Turn.SessionID = event.SessionID
	s.views.Turn.TurnID = event.TurnID
	s.views.Turn.ViewVersion++
	s.views.Turn.DerivedThroughEventID = event.EventID
	s.views.Turn.UpdatedAt = event.CreatedAt
	switch event.EventType {
	case turnstream.EventTurnStarted:
		s.views.Turn.Status = "running"
	case turnstream.EventTurnCompleted:
		s.views.Turn.Status = "completed"
	case turnstream.EventTurnFailed, turnstream.EventTurnCancelled:
		s.views.Turn.Status = "failed"
	}
	invalidations := []turnstream.ViewInvalidation{{
		Type:                  "view.invalidated",
		WorkspaceID:           event.WorkspaceID,
		SessionID:             event.SessionID,
		TurnID:                event.TurnID,
		View:                  "turn.state",
		Version:               s.views.Turn.ViewVersion,
		DerivedThroughEventID: event.EventID,
		UpdatedAt:             event.CreatedAt,
	}}
	if event.EventType == turnstream.EventAssistantContentDelta {
		if !event.AssistantDeltaAuthorized(s.scope.AuthorizedModelProducerID) {
			s.views.Errors = append(s.views.Errors, turnstream.ProjectionError{EventID: event.EventID, Type: "unauthorized_assistant_delta", Message: "assistant content delta emitted by unauthorized producer"})
			return s.views, invalidations, nil
		}
		payload, err := turnstream.DecodeAssistantDeltaPayload(event.Payload)
		if err != nil {
			s.views.Errors = append(s.views.Errors, turnstream.ProjectionError{EventID: event.EventID, Type: "decode_failed", Message: err.Error()})
			return s.views, invalidations, nil
		}
		assistantID := event.AssistantMessageID
		if assistantID == "" {
			assistantID = "assistant"
		}
		assistant := s.views.Assistants[assistantID]
		assistant.AssistantMessageID = assistantID
		assistant.Text += payload.Text
		assistant.TypedParts = []turnstream.Part{{Type: "markdown", Text: assistant.Text}}
		assistant.ViewVersion++
		assistant.DerivedThroughEventID = event.EventID
		assistant.UpdatedAt = event.CreatedAt
		s.views.Assistants[assistantID] = assistant
		invalidations = append(invalidations, turnstream.ViewInvalidation{
			Type:                  "view.invalidated",
			WorkspaceID:           event.WorkspaceID,
			SessionID:             event.SessionID,
			TurnID:                event.TurnID,
			View:                  "assistant",
			AssistantMessageID:    assistantID,
			Version:               assistant.ViewVersion,
			DerivedThroughEventID: event.EventID,
			UpdatedAt:             event.CreatedAt,
		})
	}
	if event.EventType == turnstream.EventAssistantMessageDone {
		payload, err := turnstream.DecodeAssistantDonePayload(event.Payload)
		if err != nil {
			s.views.Errors = append(s.views.Errors, turnstream.ProjectionError{EventID: event.EventID, Type: "decode_failed", Message: err.Error()})
			return s.views, invalidations, nil
		}
		assistantID := event.AssistantMessageID
		if assistantID == "" {
			assistantID = "assistant"
		}
		assistant := s.views.Assistants[assistantID]
		assistant.AssistantMessageID = assistantID
		if strings.TrimSpace(payload.FinishReason) != "" {
			assistant.FinishReason = payload.FinishReason
		}
		assistant.ViewVersion++
		assistant.DerivedThroughEventID = event.EventID
		assistant.UpdatedAt = event.CreatedAt
		s.views.Assistants[assistantID] = assistant
		invalidations = append(invalidations, turnstream.ViewInvalidation{
			Type:                  "view.invalidated",
			WorkspaceID:           event.WorkspaceID,
			SessionID:             event.SessionID,
			TurnID:                event.TurnID,
			View:                  "assistant",
			AssistantMessageID:    assistantID,
			Version:               assistant.ViewVersion,
			DerivedThroughEventID: event.EventID,
			UpdatedAt:             event.CreatedAt,
		})
	}
	return s.views, invalidations, nil
}

func (s *persistentTurnEventSink) canonicalEvent(event streamEvent) (turnstream.Event, bool) {
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	producerID := "lifecycle"
	producerType := turnstream.ProducerLifecycle
	producerPriority := 10
	eventType := ""
	payload := map[string]any{"legacyType": event.Type}
	seq := uint64(0)
	assistantID := ""
	switch event.Type {
	case "start":
		s.lifeSeq++
		seq = s.lifeSeq
		eventType = turnstream.EventTurnStarted
	case "done":
		s.lifeSeq++
		seq = s.lifeSeq
		eventType = turnstream.EventTurnCompleted
		payload["durationMs"] = event.DurationMS
	case "error":
		s.lifeSeq++
		seq = s.lifeSeq
		eventType = turnstream.EventTurnFailed
		payload["error"] = event.Error
	case "heartbeat":
		s.lifeSeq++
		seq = s.lifeSeq
		eventType = turnstream.EventHeartbeat
		payload["durationMs"] = event.DurationMS
	case "text":
		s.modelSeq++
		seq = s.modelSeq
		producerID = s.scope.AuthorizedModelProducerID
		producerType = turnstream.ProducerModelStream
		producerPriority = 20
		eventType = turnstream.EventAssistantContentDelta
		assistantID = "assistant"
		payload = map[string]any{"text": event.Text}
	case "finish":
		s.modelSeq++
		seq = s.modelSeq
		producerID = s.scope.AuthorizedModelProducerID
		producerType = turnstream.ProducerModelStream
		producerPriority = 20
		eventType = turnstream.EventAssistantMessageDone
		assistantID = "assistant"
		payload = map[string]any{"finishReason": event.FinishReason}
	default:
		return turnstream.Event{}, false
	}
	encoded, _ := json.Marshal(payload)
	eventID := turnstream.NewEventID(turnstream.EventIDParts{
		TurnEpoch:           1,
		LogicalTimeUnixNano: now.UnixNano(),
		ProducerPriority:    producerPriority,
		ProducerID:          producerID,
		ProducerSeq:         seq,
		RandomSuffix:        fmt.Sprintf("%06d", seq),
	})
	return turnstream.Event{
		SchemaVersion:      turnstream.SchemaVersion,
		Codec:              turnstream.CodecJSON,
		EventID:            eventID,
		WorkspaceID:        s.scope.WorkspaceID,
		SessionID:          s.scope.SessionID,
		TurnID:             s.scope.TurnID,
		TurnEpoch:          1,
		ProducerID:         producerID,
		ProducerType:       producerType,
		ProducerPriority:   producerPriority,
		ProducerSeq:        seq,
		EventType:          eventType,
		CreatedAt:          now.Format(time.RFC3339Nano),
		ObservedAt:         now.Format(time.RFC3339Nano),
		AssistantMessageID: assistantID,
		Payload:            encoded,
	}, true
}

func workspaceIDForTurnStream(workspaceRoot string) string {
	if strings.TrimSpace(workspaceRoot) == "" {
		return "default"
	}
	return strings.TrimSpace(workspaceRoot)
}
