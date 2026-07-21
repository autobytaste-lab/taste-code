// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"net/http"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/turnstream"
)

func (s *Server) turnStreamStore() *turnstream.Store {
	if s.turnStreamStoreForTest != nil {
		return s.turnStreamStoreForTest
	}
	if s.runtimeStore == nil || !s.runtimeStore.BadgerAvailable() {
		return nil
	}
	return turnstream.NewStore(s.runtimeStore.KV())
}

func (s *Server) handleTurnAssistantView(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	store := s.turnStreamStore()
	if store == nil || !store.Available() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "turn stream store is unavailable"})
		return
	}
	q := r.URL.Query()
	workspaceID := strings.TrimSpace(q.Get("workspaceId"))
	sessionID := strings.TrimSpace(q.Get("sessionId"))
	turnID := strings.TrimSpace(q.Get("turnId"))
	assistantID := firstNonEmpty(strings.TrimSpace(q.Get("assistantMessageId")), "assistant")
	view, found, err := store.GetAssistantView(workspaceID, sessionID, turnID, assistantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "assistant view not found"})
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleTurnStateView(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	store := s.turnStreamStore()
	if store == nil || !store.Available() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "turn stream store is unavailable"})
		return
	}
	q := r.URL.Query()
	view, found, err := store.GetTurnStateView(strings.TrimSpace(q.Get("workspaceId")), strings.TrimSpace(q.Get("sessionId")), strings.TrimSpace(q.Get("turnId")))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "turn state view not found"})
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleTurnRawEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	store := s.turnStreamStore()
	if store == nil || !store.Available() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "turn stream store is unavailable"})
		return
	}
	q := r.URL.Query()
	events, err := store.ListTurnEvents(strings.TrimSpace(q.Get("workspaceId")), strings.TrimSpace(q.Get("sessionId")), strings.TrimSpace(q.Get("turnId")))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, events)
}
