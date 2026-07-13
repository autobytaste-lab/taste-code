// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
)

// Server.handleUIErrors implements the handle ui errors operation for the Server receiver.
func (s *Server) handleUIErrors(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, uiErrorListResponse{Errors: s.peekUIErrors()})
	case http.MethodPost:
		var req uiErrorRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		message := strings.TrimSpace(req.Message)
		if message == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "message is required"})
			return
		}
		entry, err := s.recordUIError(req)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, entry)
	default:
		w.Header().Set("Allow", http.MethodGet+", "+http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// Server.recordUIError implements the record ui error operation for the Server receiver.
func (s *Server) recordUIError(req uiErrorRequest) (uiErrorDTO, error) {
	timestamp := strings.TrimSpace(req.Timestamp)
	if timestamp == "" {
		timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	entry := uiErrorDTO{
		Kind:      truncateUIErrorField(req.Kind, 80),
		Message:   truncateUIErrorField(req.Message, 800),
		Stack:     truncateUIErrorField(req.Stack, 4000),
		Library:   truncateUIErrorField(req.Library, 160),
		Context:   truncateUIErrorField(req.Context, 240),
		ChatID:    truncateUIErrorField(req.ChatID, 120),
		Route:     truncateUIErrorField(req.Route, 240),
		UserAgent: truncateUIErrorField(req.UserAgent, 240),
		Timestamp: timestamp,
	}
	if s.runtimeStore != nil {
		persisted, err := s.runtimeStore.InsertUIError(runtimeUIErrorFromDTO(entry))
		if err != nil {
			return uiErrorDTO{}, err
		}
		entry = uiErrorDTOFromRuntime(persisted)
	} else {
		s.uiErrorMu.Lock()
		s.nextUIErrorID++
		entry.ID = fmt.Sprintf("ui-error-%d", s.nextUIErrorID)
		s.uiErrors = append(s.uiErrors, entry)
		if len(s.uiErrors) > 50 {
			s.uiErrors = append([]uiErrorDTO(nil), s.uiErrors[len(s.uiErrors)-50:]...)
		}
		s.uiErrorMu.Unlock()
	}
	logger.Default().Info("webui client error reported",
		"id", entry.ID,
		"kind", entry.Kind,
		"message", entry.Message,
		"context", entry.Context,
	)
	s.recordUIErrorDiagnostics(entry)
	return entry, nil
}

// Server.uiErrorDiagnosticsSessionID implements the ui error diagnostics session id operation
// for the Server receiver.
func (s *Server) uiErrorDiagnosticsSessionID(chatID string) string {
	if s == nil {
		return "tastecode_ui"
	}
	if sessionID := strings.TrimSpace(s.cfg.SessionID); sessionID != "" {
		return sessionID
	}
	if sessionID := strings.TrimSpace(chatID); sessionID != "" {
		return sessionID
	}
	return "tastecode_ui"
}

// Server.recordUIErrorDiagnostics implements the record ui error diagnostics operation for the
// Server receiver.
func (s *Server) recordUIErrorDiagnostics(entry uiErrorDTO) {
	if s == nil || strings.TrimSpace(entry.Message) == "" {
		return
	}
	workspaceRoot := strings.TrimSpace(s.cfg.CWD)
	if workspaceRoot == "" {
		return
	}
	sessionID := s.uiErrorDiagnosticsSessionID(entry.ChatID)
	metadata, _ := json.Marshal(map[string]string{
		"id":         entry.ID,
		"kind":       entry.Kind,
		"library":    entry.Library,
		"context":    entry.Context,
		"chat_id":    entry.ChatID,
		"route":      entry.Route,
		"user_agent": entry.UserAgent,
	})
	recorder := runtimepkg.NewToolErrorDiagnosticsRecorder(runtimepkg.ToolErrorDiagnosticsOptions{
		WorkspaceRoot:   workspaceRoot,
		SessionID:       sessionID,
		DiagnosticsRoot: filepath.Join(workspaceRoot, ".tastecode", "diagnostics"),
		Logger:          logger.Default(),
	})
	if err := recorder.RecordToolFailure(runtimepkg.ToolErrorDiagnosticEvent{
		Source:            "tastecode_ui.app_error",
		ToolName:          "tastecode_ui",
		CanonicalToolName: "tastecode_ui",
		Input:             string(metadata),
		RawOutput:         entry.Stack,
		FailureOutput:     entry.Message,
		Error:             entry.Message,
		ErrorCategory:     "app_error",
	}); err != nil {
		logger.Default().Error("webui.ui_error_diagnostics_record_failed", err, "session_id", sessionID, "message", entry.Message)
	}
}

// Server.peekUIErrors implements the peek ui errors operation for the Server receiver.
func (s *Server) peekUIErrors() []uiErrorDTO {
	if errors, _ := s.peekUIErrorsFromDiagnostics(50); len(errors) > 0 {
		return errors
	}
	if s.runtimeStore != nil {
		records, err := s.runtimeStore.ListUIErrors(50)
		if err != nil {
			logger.Default().Error("webui.ui_errors_list_failed", err)
			return []uiErrorDTO{}
		}
		return uiErrorDTOsFromRuntime(records)
	}
	s.uiErrorMu.Lock()
	defer s.uiErrorMu.Unlock()
	return append([]uiErrorDTO(nil), s.uiErrors...)
}

// Server.peekUIErrorsFromDiagnostics implements the peek ui errors from diagnostics operation
// for the Server receiver.
func (s *Server) peekUIErrorsFromDiagnostics(limit int) ([]uiErrorDTO, uint64) {
	if s == nil || limit == 0 {
		return nil, 0
	}
	workspaceRoot := strings.TrimSpace(s.cfg.CWD)
	if workspaceRoot == "" {
		return nil, 0
	}
	sessionID := s.uiErrorDiagnosticsSessionID("")
	dir := filepath.Join(workspaceRoot, ".tastecode", "diagnostics", sessionID)
	drainedThrough, hasDrainMarker := readUIErrorDiagnosticsDrainedThrough(dir)
	eventsPath := filepath.Join(dir, "events.jsonl")
	data, err := os.ReadFile(eventsPath)
	if err != nil {
		if !os.IsNotExist(err) {
			logger.Default().Error("webui.ui_error_diagnostics_read_failed", err, "session_id", sessionID)
		}
		return nil, drainedThrough
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 1 && strings.TrimSpace(lines[0]) == "" {
		return nil, drainedThrough
	}
	errors := make([]uiErrorDTO, 0, len(lines))
	maxSequence := drainedThrough
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var event runtimepkg.ToolErrorDiagnosticEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			logger.Default().Error("webui.ui_error_diagnostics_decode_failed", err, "session_id", sessionID)
			continue
		}
		if event.Source != "tastecode_ui.app_error" || event.CanonicalToolName != "tastecode_ui" {
			continue
		}
		if hasDrainMarker && event.Sequence <= drainedThrough {
			continue
		}
		if event.Sequence > maxSequence {
			maxSequence = event.Sequence
		}
		errors = append(errors, uiErrorDTOFromDiagnosticEvent(event))
	}
	if limit > 0 && len(errors) > limit {
		errors = errors[len(errors)-limit:]
	}
	return errors, maxSequence
}

// readUIErrorDiagnosticsDrainedThrough implements the read ui error diagnostics drained
// through operation.
func readUIErrorDiagnosticsDrainedThrough(dir string) (uint64, bool) {
	data, err := os.ReadFile(filepath.Join(dir, "ui_errors_drained_through"))
	if err != nil {
		return 0, false
	}
	value, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

// writeUIErrorDiagnosticsDrainedThrough implements the write ui error diagnostics drained
// through operation.
func writeUIErrorDiagnosticsDrainedThrough(dir string, sequence uint64) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		logger.Default().Error("webui.ui_error_diagnostics_drain_marker_dir_failed", err, "dir", dir)
		return
	}
	if err := os.WriteFile(filepath.Join(dir, "ui_errors_drained_through"), []byte(strconv.FormatUint(sequence, 10)), 0644); err != nil {
		logger.Default().Error("webui.ui_error_diagnostics_drain_marker_write_failed", err, "dir", dir)
	}
}

// uiErrorDTOFromDiagnosticEvent implements the ui error dto from diagnostic event operation.
func uiErrorDTOFromDiagnosticEvent(event runtimepkg.ToolErrorDiagnosticEvent) uiErrorDTO {
	metadata := map[string]string{}
	_ = json.Unmarshal([]byte(event.Input), &metadata)
	message := strings.TrimSpace(event.Error)
	if message == "" {
		message = event.FailureOutput
	}
	return uiErrorDTO{
		ID:        firstNonEmpty(metadata["id"], fmt.Sprintf("diagnostic-%d", event.Sequence)),
		Kind:      metadata["kind"],
		Message:   message,
		Stack:     event.RawOutput,
		Library:   metadata["library"],
		Context:   metadata["context"],
		ChatID:    metadata["chat_id"],
		Route:     metadata["route"],
		UserAgent: metadata["user_agent"],
		Timestamp: event.Timestamp,
	}
}

// Server.drainUIErrorSummary implements the drain ui error summary operation for the Server receiver.
func (s *Server) drainUIErrorSummary() *uiErrorSummaryDTO {
	if errors, maxSequence := s.peekUIErrorsFromDiagnostics(50); len(errors) > 0 {
		workspaceRoot := strings.TrimSpace(s.cfg.CWD)
		sessionID := s.uiErrorDiagnosticsSessionID("")
		writeUIErrorDiagnosticsDrainedThrough(filepath.Join(workspaceRoot, ".tastecode", "diagnostics", sessionID), maxSequence)
		s.discardLegacyUIErrors()
		return summarizeUIErrors(errors)
	}
	if s.runtimeStore != nil {
		records, err := s.runtimeStore.DrainUIErrors(50)
		if err != nil {
			logger.Default().Error("webui.ui_errors_drain_failed", err)
			return nil
		}
		errors := uiErrorDTOsFromRuntime(records)
		if len(errors) == 0 {
			return nil
		}
		return summarizeUIErrors(errors)
	}
	s.uiErrorMu.Lock()
	errors := append([]uiErrorDTO(nil), s.uiErrors...)
	s.uiErrors = nil
	s.uiErrorMu.Unlock()
	if len(errors) == 0 {
		return nil
	}
	return summarizeUIErrors(errors)
}

// Server.discardLegacyUIErrors implements the discard legacy ui errors operation for the
// Server receiver.
func (s *Server) discardLegacyUIErrors() {
	if s == nil {
		return
	}
	if s.runtimeStore != nil {
		if _, err := s.runtimeStore.DrainUIErrors(50); err != nil {
			logger.Default().Error("webui.ui_errors_legacy_discard_failed", err)
		}
		return
	}
	s.uiErrorMu.Lock()
	s.uiErrors = nil
	s.uiErrorMu.Unlock()
}

// runtimeUIErrorFromDTO implements the runtime ui error from dto operation.
func runtimeUIErrorFromDTO(entry uiErrorDTO) runtimepkg.RuntimeUIErrorRecord {
	return runtimepkg.RuntimeUIErrorRecord{
		ID:        entry.ID,
		Kind:      entry.Kind,
		Message:   entry.Message,
		Stack:     entry.Stack,
		Library:   entry.Library,
		Context:   entry.Context,
		ChatID:    entry.ChatID,
		Route:     entry.Route,
		UserAgent: entry.UserAgent,
		Timestamp: entry.Timestamp,
	}
}

// uiErrorDTOFromRuntime implements the ui error dto from runtime operation.
func uiErrorDTOFromRuntime(record runtimepkg.RuntimeUIErrorRecord) uiErrorDTO {
	return uiErrorDTO{
		ID:        record.ID,
		Kind:      record.Kind,
		Message:   record.Message,
		Stack:     record.Stack,
		Library:   record.Library,
		Context:   record.Context,
		ChatID:    record.ChatID,
		Route:     record.Route,
		UserAgent: record.UserAgent,
		Timestamp: record.Timestamp,
	}
}

// uiErrorDTOsFromRuntime implements the ui error dt os from runtime operation.
func uiErrorDTOsFromRuntime(records []runtimepkg.RuntimeUIErrorRecord) []uiErrorDTO {
	errors := make([]uiErrorDTO, 0, len(records))
	for _, record := range records {
		errors = append(errors, uiErrorDTOFromRuntime(record))
	}
	return errors
}

// summarizeUIErrors implements the summarize ui errors operation.
func summarizeUIErrors(errors []uiErrorDTO) *uiErrorSummaryDTO {
	count := len(errors)
	first := errors[0]
	summary := fmt.Sprintf("%d TasteCode UI error%s captured after this turn. First: %s", count, plural(count), first.Message)
	prompt := fmt.Sprintf("Investigate the captured TasteCode UI error telemetry from the last conversation turn, then write a concrete plan to improve, fix, and optimize tastecode_ui. Include likely root cause, affected UI surface, files to inspect, tests to add, and implementation steps. First error: %s", first.Message)
	return &uiErrorSummaryDTO{
		Count:           count,
		Errors:          errors,
		Summary:         summary,
		SuggestedPrompt: prompt,
	}
}

// plural implements the plural operation.
func plural(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}

// truncateUIErrorField implements the truncate ui error field operation.
func truncateUIErrorField(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 || len(value) <= limit {
		return value
	}
	return value[:limit] + "..."
}
