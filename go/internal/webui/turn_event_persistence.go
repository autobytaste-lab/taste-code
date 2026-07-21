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
	events   []turnstream.Event
}

func newPersistentTurnEventSink(store *turnstream.Store, scope persistentTurnScope) *persistentTurnEventSink {
	return &persistentTurnEventSink{store: store, scope: scope}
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
	s.events = append(s.events, canonical)
	events := append([]turnstream.Event(nil), s.events...)
	s.mu.Unlock()
	views, invalidations, err := turnstream.MaterializeTurn(events, turnstream.MaterializeOptions{AuthorizedModelProducerID: s.scope.AuthorizedModelProducerID})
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
