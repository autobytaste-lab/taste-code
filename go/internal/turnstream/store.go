package turnstream

import (
	"encoding/json"
	"fmt"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

type Store struct {
	kv *kvstore.Store
}

func NewStore(kv *kvstore.Store) *Store {
	return &Store{kv: kv}
}

func (s *Store) Available() bool {
	return s != nil && s.kv != nil
}

func (s *Store) Append(event Event) error {
	if !s.Available() {
		return fmt.Errorf("turn stream store is unavailable")
	}
	if err := event.Validate(); err != nil {
		return fmt.Errorf("validate turn stream event: %w", err)
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal turn stream event: %w", err)
	}
	key := StreamEventKey(event.WorkspaceID, event.SessionID, event.TurnID, event.EventID)
	if err := s.kv.Put(Namespace, key, encoded); err != nil {
		return fmt.Errorf("append turn stream event: %w", err)
	}
	return nil
}

func (s *Store) ListTurnEvents(workspaceID, sessionID, turnID string) ([]Event, error) {
	if !s.Available() {
		return nil, fmt.Errorf("turn stream store is unavailable")
	}
	entries, err := s.kv.ListPrefix(Namespace, StreamTurnPrefix(workspaceID, sessionID, turnID))
	if err != nil {
		return nil, err
	}
	events := make([]Event, 0, len(entries))
	for _, entry := range entries {
		var event Event
		if err := json.Unmarshal(entry.Value, &event); err != nil {
			return nil, fmt.Errorf("decode turn stream event key=%q: %w", entry.Key, err)
		}
		events = append(events, event)
	}
	return events, nil
}

func (s *Store) PutView(key string, view any) error {
	if !s.Available() {
		return fmt.Errorf("turn stream store is unavailable")
	}
	encoded, err := json.Marshal(view)
	if err != nil {
		return fmt.Errorf("marshal view: %w", err)
	}
	if err := s.kv.Put(Namespace, key, encoded); err != nil {
		return fmt.Errorf("put view key=%q: %w", key, err)
	}
	return nil
}

func (s *Store) GetView(key string, out any) (bool, error) {
	if !s.Available() {
		return false, fmt.Errorf("turn stream store is unavailable")
	}
	data, found, err := s.kv.Get(Namespace, key)
	if err != nil || !found {
		return found, err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return true, fmt.Errorf("decode view key=%q: %w", key, err)
	}
	return true, nil
}

func (s *Store) SaveTurnViews(views TurnViews) error {
	if views.Turn.WorkspaceID != "" {
		if err := s.PutView(ViewTurnStateKey(views.Turn.WorkspaceID, views.Turn.SessionID, views.Turn.TurnID), views.Turn); err != nil {
			return err
		}
	}
	for _, assistant := range views.Assistants {
		key := ViewAssistantKey(views.Turn.WorkspaceID, views.Turn.SessionID, views.Turn.TurnID, assistant.AssistantMessageID)
		if err := s.PutView(key, assistant); err != nil {
			return err
		}
	}
	for _, tool := range views.Tools {
		key := ViewToolKey(views.Turn.WorkspaceID, views.Turn.SessionID, views.Turn.TurnID, tool.ToolCallID)
		if err := s.PutView(key, tool); err != nil {
			return err
		}
	}
	if views.Metrics.ViewVersion > 0 {
		if err := s.PutView(ViewMetricsKey(views.Turn.WorkspaceID, views.Turn.SessionID, views.Turn.TurnID), views.Metrics); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) GetAssistantView(workspaceID, sessionID, turnID, assistantMessageID string) (AssistantView, bool, error) {
	var view AssistantView
	found, err := s.GetView(ViewAssistantKey(workspaceID, sessionID, turnID, assistantMessageID), &view)
	return view, found, err
}

func (s *Store) GetTurnStateView(workspaceID, sessionID, turnID string) (TurnStateView, bool, error) {
	var view TurnStateView
	found, err := s.GetView(ViewTurnStateKey(workspaceID, sessionID, turnID), &view)
	return view, found, err
}
