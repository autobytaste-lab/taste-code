// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
)

// Server.handleLogs implements the handle logs operation for the Server receiver.
func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	limit := 300
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "limit must be a positive integer"})
			return
		}
		limit = min(parsed, 2000)
	}
	scope := s.logRequestScope(r)
	sources := candidateLogSources(s.cfg, scope.sessionIDs())
	resp := logsResponse{
		Sources: make([]logSourceDTO, 0, len(sources)),
		Lines:   make([]logLineDTO, 0, limit),
		Scope: logScopeDTO{
			ChatID:    scope.chatID,
			SessionID: scope.primarySessionID(),
			Workspace: filepath.ToSlash(scope.workspaceRoot),
		},
	}
	perSource := max(20, limit/max(1, len(sources)))
	for _, source := range sources {
		info, err := os.Stat(source.Path)
		dto := logSourceDTO{Kind: source.Kind, Path: filepath.ToSlash(source.Path)}
		if err != nil {
			if !os.IsNotExist(err) {
				dto.Error = err.Error()
			}
			resp.Sources = append(resp.Sources, dto)
			continue
		}
		if info.IsDir() {
			dto.Error = "source is a directory"
			resp.Sources = append(resp.Sources, dto)
			continue
		}
		dto.Exists = true
		dto.Size = info.Size()
		dto.Modified = info.ModTime().Format(time.RFC3339)
		lines, readErr := tailLogLines(source.Path, perSource, 2*1024*1024)
		if readErr != nil {
			dto.Error = readErr.Error()
			resp.Sources = append(resp.Sources, dto)
			continue
		}
		resp.Sources = append(resp.Sources, dto)
		for _, line := range lines {
			if strings.TrimSpace(line) == "" {
				continue
			}
			parsed := parseLogLineDTO(source, line)
			if !scope.matches(parsed, source) {
				continue
			}
			resp.Lines = append(resp.Lines, parsed)
		}
	}
	sort.SliceStable(resp.Lines, func(i, j int) bool {
		left, leftErr := time.Parse(time.RFC3339Nano, resp.Lines[i].Timestamp)
		right, rightErr := time.Parse(time.RFC3339Nano, resp.Lines[j].Timestamp)
		if leftErr == nil && rightErr == nil && !left.Equal(right) {
			return left.Before(right)
		}
		return resp.Lines[i].Source < resp.Lines[j].Source
	})
	if len(resp.Lines) > limit {
		resp.Lines = resp.Lines[len(resp.Lines)-limit:]
	}
	writeJSON(w, http.StatusOK, resp)
}

type logRequestScope struct {
	chatID        string
	workspaceRoot string
	sessionID     string
	agentIDs      map[string]bool
}

// Server.logRequestScope implements the log request scope operation for the Server receiver.
func (s *Server) logRequestScope(r *http.Request) logRequestScope {
	scope := logRequestScope{agentIDs: map[string]bool{}}
	if r != nil {
		scope.chatID = strings.TrimSpace(r.URL.Query().Get("chatId"))
		scope.sessionID = strings.TrimSpace(firstNonEmpty(
			r.URL.Query().Get("sessionId"),
			r.URL.Query().Get("sessionID"),
		))
	}
	scope.workspaceRoot = s.requestWorkspaceRoot(r)
	if scope.sessionID == "" && scope.chatID != "" && s.cfg.LogSessionForChat != nil {
		if sessionID, err := s.cfg.LogSessionForChat(scope.chatID, scope.workspaceRoot); err == nil {
			scope.sessionID = strings.TrimSpace(sessionID)
		}
	}
	if workforce := s.currentWorkforce(r); workforce != nil {
		for _, team := range workforce.Teams {
			for _, agent := range team.Agents {
				if id := strings.TrimSpace(agent.AgentID); id != "" {
					scope.agentIDs[id] = true
				}
			}
		}
		for _, agent := range workforce.Agents {
			if id := strings.TrimSpace(agent.AgentID); id != "" {
				scope.agentIDs[id] = true
			}
		}
	}
	return scope
}

// logRequestScope.active implements the active operation for the logRequestScope receiver.
func (s logRequestScope) active() bool {
	return s.chatID != "" || s.sessionID != ""
}

// logRequestScope.primarySessionID implements the primary session id operation for the
// logRequestScope receiver.
func (s logRequestScope) primarySessionID() string {
	return strings.TrimSpace(s.sessionID)
}

// logRequestScope.sessionIDs implements the session i ds operation for the logRequestScope receiver.
func (s logRequestScope) sessionIDs() []string {
	if strings.TrimSpace(s.sessionID) == "" {
		return nil
	}
	return []string{strings.TrimSpace(s.sessionID)}
}

// logRequestScope.matches implements the matches operation for the logRequestScope receiver.
func (s logRequestScope) matches(line logLineDTO, source logSource) bool {
	if !s.active() {
		return true
	}
	if s.chatID != "" && strings.TrimSpace(line.ChatID) == s.chatID {
		return true
	}
	if s.sessionID != "" {
		if strings.TrimSpace(line.SessionID) == s.sessionID {
			return true
		}
		if strings.TrimSpace(source.SessionID) == s.sessionID {
			return true
		}
	}
	if len(s.agentIDs) > 0 {
		for _, key := range []string{"agent_id", "agentId", "agent"} {
			if s.agentIDs[strings.TrimSpace(line.Fields[key])] {
				return true
			}
		}
	}
	return false
}

type logSource struct {
	Kind      string
	Path      string
	SessionID string
}

// candidateLogSources implements the candidate log sources operation.
func candidateLogSources(cfg Config, scopedSessionIDs []string) []logSource {
	seen := map[string]bool{}
	sources := make([]logSource, 0, 6)
	add := func(kind string, path string, sessionID string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		key := filepath.Clean(path)
		if seen[key] {
			return
		}
		seen[key] = true
		sources = append(sources, logSource{Kind: kind, Path: key, SessionID: strings.TrimSpace(sessionID)})
	}
	for _, path := range cfg.LogPaths {
		add("custom", path, "")
	}
	active := logger.Default()
	add("process", active.Path(), "")
	add("process", logger.DefaultLogPath(), "")
	sessionIDs := uniqueSortedStrings(scopedSessionIDs)
	if len(sessionIDs) == 0 && strings.TrimSpace(cfg.SessionID) != "" {
		sessionIDs = []string{strings.TrimSpace(cfg.SessionID)}
	}
	for _, sessionID := range sessionIDs {
		add("session", active.SessionLogPath(sessionID), sessionID)
		add("session", logger.DefaultSessionLogPath(sessionID), sessionID)
		add("trace", active.TracePath(sessionID), sessionID)
		add("trace", logger.DefaultTracePath(sessionID), sessionID)
	}
	return sources
}

// tailLogLines implements the tail log lines operation.
func tailLogLines(path string, maxLines int, maxBytes int64) ([]string, error) {
	if maxLines <= 0 {
		return nil, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	size := info.Size()
	start := int64(0)
	if maxBytes > 0 && size > maxBytes {
		start = size - maxBytes
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if start > 0 {
		if _, err := file.Seek(start, io.SeekStart); err != nil {
			return nil, err
		}
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	text := strings.TrimRight(string(data), "\n")
	if start > 0 {
		if idx := strings.IndexByte(text, '\n'); idx >= 0 {
			text = text[idx+1:]
		}
	}
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	lines := strings.Split(text, "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return lines, nil
}

// parseLogLineDTO implements the parse log line dto operation.
func parseLogLineDTO(source logSource, line string) logLineDTO {
	dto := logLineDTO{
		Kind:      source.Kind,
		Source:    filepath.ToSlash(source.Path),
		SessionID: strings.TrimSpace(source.SessionID),
		Line:      line,
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(line), &parsed); err != nil {
		dto.Message = previewLogMessage(line)
		return dto
	}
	dto.Timestamp = firstLogString(parsed, "time", "timestamp", "ts")
	dto.Level = strings.ToUpper(firstLogString(parsed, "level", "severity", "type"))
	dto.Message = firstLogString(parsed, "msg", "message", "name", "event")
	dto.ChatID = firstLogString(parsed, "chat_id", "chatId", "chat")
	if sessionID := firstLogString(parsed, "session_id", "sessionId", "session"); sessionID != "" {
		dto.SessionID = sessionID
	}
	dto.Error = firstLogString(parsed, "error", "err", "exception", "panic")
	dto.Fields = compactLogFields(parsed)
	if dto.Message == "" {
		dto.Message = previewLogMessage(line)
	}
	return dto
}

// compactLogFields implements the compact log fields operation.
func compactLogFields(parsed map[string]interface{}) map[string]string {
	keys := []string{
		"tool", "tool_name", "toolName", "command", "path", "file", "cwd",
		"workspace", "workspaceRoot", "provider", "model", "status", "duration_ms",
		"exit_code", "operation", "phase", "turn_id", "request_id",
		"agent_id", "agentId", "agent", "name", "activity", "event", "derived_state",
		"manifest_file", "output_file", "workspace_mode",
	}
	fields := map[string]string{}
	for _, key := range keys {
		if value, ok := parsed[key]; ok {
			text := strings.TrimSpace(fmt.Sprint(value))
			if text != "" && text != "<nil>" {
				fields[key] = text
			}
		}
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

// firstLogString implements the first log string operation.
func firstLogString(parsed map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value, ok := parsed[key]; ok {
			text := strings.TrimSpace(fmt.Sprint(value))
			if text != "" && text != "<nil>" {
				return text
			}
		}
	}
	return ""
}

// previewLogMessage implements the preview log message operation.
func previewLogMessage(line string) string {
	line = strings.TrimSpace(line)
	if len(line) > 160 {
		return line[:160] + "..."
	}
	return line
}
