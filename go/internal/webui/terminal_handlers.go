// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/gorilla/websocket"
)

var terminalWSUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

// Server.handleTerminals implements the handle terminals operation for the Server receiver.
func (s *Server) handleTerminals(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, terminalListResponse{Terminals: s.terminalDTOs()})
	case http.MethodPost:
		var req terminalCreateRequest
		if r.Body != nil {
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
				return
			}
		}
		s.terminalMu.Lock()
		terminal := s.createTerminalLocked(req.Name, req.CWD)
		dto := terminalToDTO(terminal)
		s.terminalMu.Unlock()
		writeJSON(w, http.StatusCreated, dto)
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
	}
}

// Server.handleTerminalAction implements the handle terminal action operation for the Server receiver.
func (s *Server) handleTerminalAction(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/api/terminals/")
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	if len(parts) != 2 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id := parts[0]
	switch parts[1] {
	case "ws":
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		s.handleTerminalWebSocket(w, r, id)
	case "run":
		if r.Method != http.MethodPost {
			methodNotAllowed(w, http.MethodPost)
			return
		}
		s.handleTerminalRun(w, r, id)
	default:
		http.NotFound(w, r)
	}
}

// Server.handleTerminalRun implements the handle terminal run operation for the Server receiver.
func (s *Server) handleTerminalRun(w http.ResponseWriter, r *http.Request, id string) {
	var req terminalRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	command := strings.TrimSpace(req.Command)
	if command == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "command is required"})
		return
	}

	s.terminalMu.Lock()
	terminal, ok := s.terminals[id]
	s.terminalMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "terminal not found"})
		return
	}
	event := runTerminalCommand(r.Context(), terminal.CWD, command)
	s.terminalMu.Lock()
	terminal.History = append(terminal.History, event)
	if len(terminal.History) > 200 {
		terminal.History = append([]terminalEventDTO(nil), terminal.History[len(terminal.History)-200:]...)
	}
	s.terminalMu.Unlock()
	writeJSON(w, http.StatusOK, event)
}

// Server.handleTerminalWebSocket implements the handle terminal web socket operation for the
// Server receiver.
func (s *Server) handleTerminalWebSocket(w http.ResponseWriter, r *http.Request, id string) {
	terminal, ok := s.terminalByID(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "terminal not found"})
		return
	}
	if err := s.ensureTerminalPTY(terminal); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fmt.Sprintf("start terminal: %v", err)})
		return
	}
	conn, err := terminalWSUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	backlog, closed, exitCode, updates := s.subscribeTerminal(terminal)
	unsubscribed := false
	defer func() {
		if !unsubscribed {
			s.unsubscribeTerminal(terminal, updates)
		}
	}()
	if len(backlog) > 0 {
		if err := conn.WriteJSON(terminalWSMessage{Type: "output", Data: string(backlog)}); err != nil {
			return
		}
	}
	if closed {
		_ = conn.WriteJSON(terminalWSMessage{Type: "exit", ExitCode: exitCode})
		return
	}

	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		for msg := range updates {
			if err := conn.WriteJSON(msg); err != nil {
				return
			}
		}
	}()

	for {
		var msg terminalWSMessage
		if err := conn.ReadJSON(&msg); err != nil {
			break
		}
		switch msg.Type {
		case "input":
			if msg.Data != "" {
				if err := s.writeTerminalInput(terminal, msg.Data); err != nil {
					return
				}
			}
		case "resize":
			if msg.Cols > 0 && msg.Rows > 0 {
				if err := s.resizeTerminal(terminal, msg.Cols, msg.Rows); err != nil {
					return
				}
			}
		}
	}
	s.unsubscribeTerminal(terminal, updates)
	unsubscribed = true
	<-writeDone
}

// Server.terminalByID implements the terminal by id operation for the Server receiver.
func (s *Server) terminalByID(id string) (*terminalSession, bool) {
	s.terminalMu.Lock()
	defer s.terminalMu.Unlock()
	terminal, ok := s.terminals[id]
	return terminal, ok
}

// Server.terminalDTOs implements the terminal dt os operation for the Server receiver.
func (s *Server) terminalDTOs() []terminalDTO {
	s.terminalMu.Lock()
	defer s.terminalMu.Unlock()
	terminals := make([]terminalDTO, 0, len(s.terminals))
	for _, terminal := range s.terminals {
		terminals = append(terminals, terminalToDTO(terminal))
	}
	sort.SliceStable(terminals, func(i, j int) bool {
		return terminals[i].ID < terminals[j].ID
	})
	return terminals
}

// Server.createTerminalLocked implements the create terminal locked operation for the Server receiver.
func (s *Server) createTerminalLocked(name string, cwd string) *terminalSession {
	s.nextTerminalID++
	id := fmt.Sprintf("term-%d", s.nextTerminalID)
	name = strings.TrimSpace(name)
	if name == "" {
		name = fmt.Sprintf("Terminal %d", s.nextTerminalID)
	}
	resolvedCWD := safeTerminalCWD(s.cfg.CWD, cwd)
	terminal := &terminalSession{
		ID:          id,
		Name:        name,
		CWD:         resolvedCWD,
		subscribers: make(map[chan terminalWSMessage]struct{}),
	}
	s.terminals[id] = terminal
	return terminal
}
