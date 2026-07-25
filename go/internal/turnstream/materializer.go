package turnstream

import (
	"encoding/json"
	"fmt"
	"strings"
)

type MaterializeOptions struct {
	AuthorizedModelProducerID string
}

func MaterializeTurn(events []Event, options MaterializeOptions) (TurnViews, []ViewInvalidation, error) {
	views := TurnViews{
		Assistants: map[string]AssistantView{},
		Tools:      map[string]ToolView{},
	}
	invalidations := []ViewInvalidation{}
	for _, event := range events {
		if err := event.Validate(); err != nil {
			views.Errors = append(views.Errors, ProjectionError{EventID: event.EventID, Type: "validation", Message: err.Error()})
			continue
		}
		views.Turn.WorkspaceID = event.WorkspaceID
		views.Turn.SessionID = event.SessionID
		views.Turn.TurnID = event.TurnID
		views.Turn.ViewVersion++
		views.Turn.DerivedThroughEventID = event.EventID
		views.Turn.UpdatedAt = event.CreatedAt
		if event.EventType == EventTurnStarted {
			views.Turn.Status = "running"
		}
		if event.EventType == EventTurnCompleted {
			views.Turn.Status = "completed"
		}
		if event.EventType == EventTurnFailed || event.EventType == EventTurnCancelled {
			views.Turn.Status = "failed"
		}
		invalidations = append(invalidations, ViewInvalidation{
			Type:                  "view.invalidated",
			WorkspaceID:           event.WorkspaceID,
			SessionID:             event.SessionID,
			TurnID:                event.TurnID,
			View:                  "turn.state",
			Version:               views.Turn.ViewVersion,
			DerivedThroughEventID: event.EventID,
			UpdatedAt:             event.CreatedAt,
		})

		if event.EventType == EventAssistantContentDelta {
			if !event.AssistantDeltaAuthorized(options.AuthorizedModelProducerID) {
				views.Errors = append(views.Errors, ProjectionError{EventID: event.EventID, Type: "unauthorized_assistant_delta", Message: "assistant content delta emitted by unauthorized producer"})
				continue
			}
			payload, err := DecodeAssistantDeltaPayload(event.Payload)
			if err != nil {
				views.Errors = append(views.Errors, ProjectionError{EventID: event.EventID, Type: "decode_failed", Message: err.Error()})
				continue
			}
			assistantID := event.AssistantMessageID
			if assistantID == "" {
				assistantID = "assistant"
			}
			assistant := views.Assistants[assistantID]
			assistant.AssistantMessageID = assistantID
			assistant.Text += payload.Text
			assistant.TypedParts = []Part{{Type: "markdown", Text: assistant.Text}}
			assistant.ViewVersion++
			assistant.DerivedThroughEventID = event.EventID
			assistant.UpdatedAt = event.CreatedAt
		views.Assistants[assistantID] = assistant
		invalidations = append(invalidations, ViewInvalidation{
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
	if event.EventType == EventAssistantMessageDone {
		payload, err := DecodeAssistantDonePayload(event.Payload)
		if err != nil {
			views.Errors = append(views.Errors, ProjectionError{EventID: event.EventID, Type: "decode_failed", Message: err.Error()})
			continue
		}
		assistantID := event.AssistantMessageID
		if assistantID == "" {
			assistantID = "assistant"
		}
		assistant := views.Assistants[assistantID]
		assistant.AssistantMessageID = assistantID
		if strings.TrimSpace(payload.FinishReason) != "" {
			assistant.FinishReason = payload.FinishReason
		}
		assistant.ViewVersion++
		assistant.DerivedThroughEventID = event.EventID
		assistant.UpdatedAt = event.CreatedAt
		views.Assistants[assistantID] = assistant
		invalidations = append(invalidations, ViewInvalidation{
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
	}
	return views, invalidations, nil
}

func DecodeAssistantDeltaPayload(data []byte) (AssistantDeltaPayload, error) {
	var payload AssistantDeltaPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return AssistantDeltaPayload{}, fmt.Errorf("decode assistant delta payload: %w", err)
	}
	return payload, nil
}

// AssistantDonePayload is the payload of an EventAssistantMessageDone event.
// It carries the provider stop reason so the materialized AssistantView can
// surface a finish reason (e.g. for vLLM/Qwen3XML turns where the finish
// signal arrives via the SSE "finish" stream event rather than the transport
// completing). Without this, the Flutter materialized-view retirement path
// never sees a finish reason and tool spinners can stick after completion.
type AssistantDonePayload struct {
	FinishReason string `json:"finishReason,omitempty"`
}

func DecodeAssistantDonePayload(data []byte) (AssistantDonePayload, error) {
	var payload AssistantDonePayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return AssistantDonePayload{}, fmt.Errorf("decode assistant done payload: %w", err)
	}
	return payload, nil
}
