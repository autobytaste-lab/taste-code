package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// SessionStore manages persistent session storage.
type SessionStore struct {
	mu       sync.RWMutex
	basePath string
	sessions map[string]*SessionData
}

// NewSessionStore creates a new session store backed by the given directory.
func NewSessionStore(basePath string) (*SessionStore, error) {
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, fmt.Errorf("create session store dir: %w", err)
	}
	store := &SessionStore{
		basePath: basePath,
		sessions: make(map[string]*SessionData),
	}
	if err := store.loadAll(); err != nil {
		return nil, fmt.Errorf("load sessions: %w", err)
	}
	return store, nil
}

// SessionData represents a single session's persisted data.
type SessionData struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
	Messages    []SessionMessage  `json:"messages,omitempty"`
	TokenUsage  *types.TokenUsage       `json:"tokenUsage,omitempty"`
	CumulativeUsage *types.CumulativeUsage `json:"cumulativeUsage,omitempty"`
}

// SessionMessage represents a single message in a session.
type SessionMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (s *SessionStore) path(id string) string {
	return filepath.Join(s.basePath, id+".json")
}

// Save persists a single session to disk.
func (s *SessionStore) Save(session *SessionData) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}

	if err := os.WriteFile(s.path(session.ID), data, 0644); err != nil {
		return fmt.Errorf("write session file: %w", err)
	}

	s.sessions[session.ID] = session
	return nil
}

// Load retrieves a single session from disk.
func (s *SessionStore) Load(id string) (*SessionData, error) {
	s.mu.RLock()
	if sess, ok := s.sessions[id]; ok {
		s.mu.RUnlock()
		return sess, nil
	}
	s.mu.RUnlock()

	path := s.path(id)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read session file: %w", err)
	}

	var session SessionData
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, fmt.Errorf("unmarshal session: %w", err)
	}

	s.mu.Lock()
	s.sessions[id] = &session
	s.mu.Unlock()

	return &session, nil
}

// Delete removes a session from disk and memory.
func (s *SessionStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.Remove(s.path(id)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove session file: %w", err)
	}

	delete(s.sessions, id)
	return nil
}

// List returns all session IDs.
func (s *SessionStore) List() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ids := make([]string, 0, len(s.sessions))
	for id := range s.sessions {
		ids = append(ids, id)
	}
	return ids
}

// loadAll loads all sessions from disk into memory.
func (s *SessionStore) loadAll() error {
	entries, err := os.ReadDir(s.basePath)
	if err != nil {
		return fmt.Errorf("read session dir: %w", err)
	}

	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".json" {
			data, err := os.ReadFile(filepath.Join(s.basePath, entry.Name()))
			if err != nil {
				continue // skip unreadable files
			}
			var session SessionData
			if err := json.Unmarshal(data, &session); err != nil {
				continue // skip malformed files
			}
			s.sessions[session.ID] = &session
		}
	}

	return nil
}

// SessionControl manages the lifecycle of sessions.
type SessionControl struct {
	store *SessionStore
}

// NewSessionControl creates a new session control instance.
func NewSessionControl(store *SessionStore) *SessionControl {
	return &SessionControl{store: store}
}

// CreateSession creates a new session with the given title.
func (sc *SessionControl) CreateSession(title string) (*SessionData, error) {
	session := &SessionData{
		ID:        generateSessionID(),
		Title:     title,
		CreatedAt: currentTime(),
		UpdatedAt: currentTime(),
	}

	if err := sc.store.Save(session); err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	return session, nil
}

// AddMessage adds a message to an existing session.
func (sc *SessionControl) AddMessage(sessionID string, role, content string) error {
	session, err := sc.store.Load(sessionID)
	if err != nil {
		return fmt.Errorf("load session: %w", err)
	}

	session.Messages = append(session.Messages, SessionMessage{Role: role, Content: content})
	session.UpdatedAt = currentTime()

	return sc.store.Save(session)
}

// GetMessages returns all messages for a session.
func (sc *SessionControl) GetMessages(sessionID string) ([]SessionMessage, error) {
	session, err := sc.store.Load(sessionID)
	if err != nil {
		return nil, fmt.Errorf("load session: %w", err)
	}

	return session.Messages, nil
}

// UpdateTokenUsage updates the token usage for a session.
func (sc *SessionControl) UpdateTokenUsage(sessionID string, usage *types.TokenUsage) error {
	session, err := sc.store.Load(sessionID)
	if err != nil {
		return fmt.Errorf("load session: %w", err)
	}

	session.TokenUsage = usage
	session.UpdatedAt = currentTime()

	return sc.store.Save(session)
}

// UpdateCumulativeUsage updates the cumulative usage for a session.
func (sc *SessionControl) UpdateCumulativeUsage(sessionID string, usage *types.CumulativeUsage) error {
	session, err := sc.store.Load(sessionID)
	if err != nil {
		return fmt.Errorf("load session: %w", err)
	}

	session.CumulativeUsage = usage
	session.UpdatedAt = currentTime()

	return sc.store.Save(session)
}

// DeleteSession deletes a session and all its data.
func (sc *SessionControl) DeleteSession(sessionID string) error {
	return sc.store.Delete(sessionID)
}

// LoadSession retrieves a single session from disk.
func (sc *SessionControl) LoadSession(id string) (*SessionData, error) {
	return sc.store.Load(id)
}

// ListSessions returns all session IDs.
func (sc *SessionControl) ListSessions() []string {
	return sc.store.List()
}

// generateSessionID creates a unique session ID.
func generateSessionID() string {
	return fmt.Sprintf("sess_%d", currentTimeMillis())
}

// currentTime returns the current time as an ISO 8601 string.
func currentTime() string {
	return fmt.Sprintf("%d", time.Now().UnixMilli())
}

// currentTimeMillis returns the current time in milliseconds since epoch.
func currentTimeMillis() int64 {
	return time.Now().UnixMilli()
}
