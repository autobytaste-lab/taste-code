// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/logger"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/turnstream"
	"github.com/autobytaste-lab/tastecode-go/internal/workledger"
)

var errTurnStoppedByUser = errors.New("turn stopped by user")

// Server.handleTurn implements the handle turn operation for the Server receiver.
func (s *Server) handleTurn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if s.cfg.Submit == nil && s.cfg.SubmitChat == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "submit handler is not configured"})
		return
	}

	var req turnRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	if strings.TrimSpace(req.Input) == "" && !req.Resume {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "input is required"})
		return
	}
	// Rate limit check — prevents /api/turn abuse (cost, CPU, model quota)
	if s.turnRateLimiter != nil && !s.turnRateLimiter.Allow(r.RemoteAddr, true) {
		w.Header().Set("Retry-After", "30")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded — try again in 30s"})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming is not supported"})
		return
	}

	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Accel-Buffering", "no")

	start := time.Now()
	encoder := json.NewEncoder(w)
	writer := &streamWriter{encoder: encoder, flusher: flusher}
	workspaceRoot := firstNonEmpty(strings.TrimSpace(req.WorkspaceRoot), s.requestWorkspaceRoot(r))
	if s.cfg.SubmitChat != nil {
		s.handleChatTurnStream(r, req, writer, workspaceRoot, start)
		return
	}

	writer.Write(streamEvent{Type: "start"})
	stopHeartbeat := startTurnStreamHeartbeat(r.Context(), writer, start)
	defer stopHeartbeat()
	turnGit := captureTurnGitSnapshot(r.Context(), workspaceRoot)

	emit := func(event tui.BubbleREPLStreamEvent) {
		for _, outbound := range s.convertStreamEvent(event) {
			writer.Write(outbound)
		}
	}
	var result tui.BubbleREPLSubmitResult
	var err error
	if !s.turnMu.TryLock() {
		writer.Write(streamEvent{Type: "queued"})
		s.turnMu.Lock()
	}
	defer s.turnMu.Unlock()
	turnCtx := r.Context()
	if req.DangerouslyDisableSandbox {
		turnCtx = runtimepkg.ContextWithDangerouslyDisableSandbox(turnCtx)
	}
	result, err = s.cfg.Submit(turnCtx, req.Input, emit)
	turnSummary := finishTurnGitSnapshot(r.Context(), turnGit)
	if err != nil {
		logger.Default().Error("webui.turn_failed", err,
			"cwd", workspaceRoot,
			"duration_ms", time.Since(start).Milliseconds(),
			"context_cause", turnContextCause(turnCtx),
			"result_output_chars", len(result.Output),
			"result_tool_count", len(result.Tools),
		)
		stopHeartbeat()
		writer.Flush()
		if summary := s.drainUIErrorSummary(); summary != nil {
			writer.Write(streamEvent{Type: "ui_error_summary", UIErrors: summary})
		}
		writer.Write(streamEvent{
			Type:       "error",
			Error:      err.Error(),
			Result:     submitResultFromTUI(result, turnSummary),
			DurationMS: time.Since(start).Milliseconds(),
		})
		return
	}
	logger.Default().Info("webui.turn_completed",
		"cwd", workspaceRoot,
		"duration_ms", time.Since(start).Milliseconds(),
		"result_output_chars", len(result.Output),
		"result_output_preview", turnLogTextPreview(result.Output, 240),
		"result_tool_count", len(result.Tools),
		"empty_output_after_tools", strings.TrimSpace(result.Output) == "" && len(result.Tools) > 0,
	)
	stopHeartbeat()
	writer.Flush()
	if summary := s.drainUIErrorSummary(); summary != nil {
		writer.Write(streamEvent{Type: "ui_error_summary", UIErrors: summary})
	}
	writer.Write(streamEvent{
		Type:       "done",
		Result:     submitResultFromTUI(result, turnSummary),
		DurationMS: time.Since(start).Milliseconds(),
	})
}

// Server.handleChatTurnStream implements the handle chat turn stream operation for the Server
// receiver.
func (s *Server) handleChatTurnStream(r *http.Request, req turnRequest, writer *streamWriter, workspaceRoot string, start time.Time) {
	chatID := strings.TrimSpace(req.ChatID)
	if chatID == "" {
		chatID = "default"
	}
	hub, started := s.chatTurnHub(chatID, req, workspaceRoot, start)
	if hub == nil {
		writer.Write(streamEvent{
			Type:  "error",
			Error: "chat turn is not available to resume; retry without resume to start a new turn",
		})
		return
	}
	if req.Resume && !started {
		logger.Default().Info("webui.chat_turn_resumed",
			"chat_id", chatID,
			"cwd", workspaceRoot,
			"after_seq", req.AfterSeq,
		)
		// Publish the reattach heartbeat through the hub instead of writing it
		// directly to this response. Hub publication assigns a monotonic Seq and
		// retains the event for replay, so every frame delivered to a resumed
		// client advances afterSeq. A direct unsequenced heartbeat can make a
		// reconnecting client believe it made progress, then immediately close
		// with the same afterSeq and retry in a tight loop while the turn is idle.
		hub.Publish(streamEvent{Type: "heartbeat", ChatID: chatID, DurationMS: time.Since(start).Milliseconds()})
	}
	events, unsubscribe := hub.Subscribe(req.AfterSeq)
	defer unsubscribe()
	logger.Default().Debug("webui.stream_subscribed",
		"chat_id", chatID,
		"cwd", workspaceRoot,
		"after_seq", req.AfterSeq,
		"resume", req.Resume,
	)
	for {
		select {
		case event, ok := <-events:
			if !ok {
				writer.Flush()
				logger.Default().Debug("webui.stream_closed",
					"chat_id", chatID,
					"cwd", workspaceRoot,
					"last_seq", hub.LastSeq(),
				)
				return
			}
			logger.Default().Debug("webui.stream_event_emitted",
				"chat_id", chatID,
				"seq", event.Seq,
				"type", event.Type,
			)
			writer.Write(event)
		case <-r.Context().Done():
			writer.Flush()
			logger.Default().Debug("webui.stream_client_disconnected",
				"chat_id", chatID,
				"cwd", workspaceRoot,
				"last_seq", hub.LastSeq(),
			)
			return
		}
	}
}

// Server.chatTurnHub implements the chat turn hub operation for the Server receiver.
func (s *Server) chatTurnHub(chatID string, req turnRequest, workspaceRoot string, start time.Time) (*turnEventHub, bool) {
	key := turnContextKey(chatID, workspaceRoot)
	s.turnCancelMu.Lock()
	if current, ok := s.activeTurns[key]; ok && current.Hub != nil {
		if !current.Hub.Closed() || req.Resume {
			hub := current.Hub
			s.turnCancelMu.Unlock()
			return hub, false
		}
	}
	if req.Resume {
		s.turnCancelMu.Unlock()
		return nil, false
	}

	s.nextTurnID++
	turnID := s.nextTurnID
	turnIDString := fmt.Sprintf("%d", turnID)
	hub := newTurnEventHub()
	if s.runtimeStore != nil && s.runtimeStore.BadgerAvailable() {
		hub = newPersistentTurnEventHub(newPersistentTurnEventSink(turnstream.NewStore(s.runtimeStore.KV()), persistentTurnScope{
			WorkspaceID:               workspaceIDForTurnStream(workspaceRoot),
			SessionID:                 chatID,
			TurnID:                    turnIDString,
			AuthorizedModelProducerID: "model-stream",
		}))
	}
	turnCtx, cancel := context.WithCancelCause(context.Background())
	s.activeTurns[key] = activeTurn{ID: turnID, Cancel: cancel, Hub: hub, ChatID: chatID, CWD: workspaceRoot, StartedAt: start, Projector: newActiveTurnDisplayProjectionCache()}
	s.turnCancelMu.Unlock()
	logger.Default().Info("webui.chat_turn_started",
		"chat_id", chatID,
		"turn_id", turnID,
		"cwd", workspaceRoot,
		"resume", req.Resume,
		"after_seq", req.AfterSeq,
		"input_chars", len(req.Input),
	)

	go s.runChatTurn(turnCtx, cancel, turnID, chatID, workspaceRoot, req, hub, start)
	return hub, true
}

// Server.runChatTurn implements the run chat turn operation for the Server receiver.
func (s *Server) runChatTurn(ctx context.Context, cancel context.CancelCauseFunc, turnID uint64, chatID string, workspaceRoot string, req turnRequest, hub *turnEventHub, start time.Time) {
	defer cancel(nil)
	defer hub.Close()
	defer s.finishChatTurn(chatID, workspaceRoot, turnID)
	s.invalidateChatSummaryCache(workspaceRoot, chatID)

	hub.Publish(streamEvent{Type: "start", ChatID: chatID})
	stopHeartbeat := startTurnHubHeartbeat(ctx, hub, start)
	defer stopHeartbeat()
	turnGit := captureTurnGitSnapshot(context.Background(), workspaceRoot)
	emit := func(event tui.BubbleREPLStreamEvent) {
		for _, outbound := range s.convertStreamEvent(event) {
			hub.Publish(outbound)
		}
	}
	turnCtx := ctx
	if req.DangerouslyDisableSandbox {
		turnCtx = runtimepkg.ContextWithDangerouslyDisableSandbox(turnCtx)
	}
	turnCtx = ContextWithTurnEconomyMode(turnCtx, req.TurnEconomyMode)
	turnCtx = ContextWithTurnMode(turnCtx, req.TurnMode)
	result, err := s.cfg.SubmitChat(turnCtx, chatID, strings.TrimSpace(req.WorkspaceRoot), req.Input, req.ModelRoute, req.Attachments, req.SteerPrompt, emit)
	if strings.TrimSpace(result.ChatID) != "" {
		chatID = strings.TrimSpace(result.ChatID)
	} else {
		result.ChatID = chatID
	}
	s.invalidateChatSummaryCache(workspaceRoot, chatID)
	turnSummary := finishTurnGitSnapshot(context.Background(), turnGit)
	if err != nil {
		logger.Default().Error("webui.chat_turn_failed", err,
			"chat_id", chatID,
			"turn_id", turnID,
			"cwd", workspaceRoot,
			"duration_ms", time.Since(start).Milliseconds(),
			"context_cause", turnContextCause(turnCtx),
			"result_output_chars", len(result.Output),
			"result_tool_count", len(result.Tools),
		)
		stopHeartbeat()
		if summary := s.drainUIErrorSummary(); summary != nil {
			hub.Publish(streamEvent{Type: "ui_error_summary", UIErrors: summary})
		}
		hub.Publish(streamEvent{
			Type:       "error",
			ChatID:     result.ChatID,
			Error:      err.Error(),
			Result:     submitResultFromTUI(result, turnSummary),
			DurationMS: time.Since(start).Milliseconds(),
		})
		return
	}
	logger.Default().Info("webui.chat_turn_completed",
		"chat_id", chatID,
		"turn_id", turnID,
		"cwd", workspaceRoot,
		"duration_ms", time.Since(start).Milliseconds(),
		"result_output_chars", len(result.Output),
		"result_output_preview", turnLogTextPreview(result.Output, 240),
		"result_tool_count", len(result.Tools),
		"empty_output_after_tools", strings.TrimSpace(result.Output) == "" && len(result.Tools) > 0,
		"final_event_seq", hub.LastSeq(),
		"event_count", hub.EventCount(),
	)
	stopHeartbeat()
	if summary := s.drainUIErrorSummary(); summary != nil {
		hub.Publish(streamEvent{Type: "ui_error_summary", UIErrors: summary})
	}
	hub.Publish(streamEvent{
		Type:       "done",
		ChatID:     result.ChatID,
		Result:     submitResultFromTUI(result, turnSummary),
		DurationMS: time.Since(start).Milliseconds(),
	})
}

// Server.handleWorkforce implements the handle workforce operation for the Server receiver.
func (s *Server) handleWorkforce(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	workforce := s.currentWorkforce(r)
	if workforce == nil {
		writeJSON(w, http.StatusOK, workforceDTO{})
		return
	}
	writeJSON(w, http.StatusOK, filterWorkforceDTOByRequest(workforceFromTUI(*workforce), r))
}

func (s *Server) handleWorkforceTeamStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req workforceTeamStopRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	teamID := strings.TrimSpace(firstNonEmpty(req.TeamID, req.TeamId))
	if teamID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "team_id is required"})
		return
	}
	args, err := json.Marshal(map[string]interface{}{
		"team_id":            teamID,
		"delete_agent_files": req.DeleteAgentFiles,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fmt.Sprintf("failed to encode team stop request: %v", err)})
		return
	}
	raw, err := runtimepkg.DeleteTeam(string(args))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	var body map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"result": raw})
		return
	}
	writeJSON(w, http.StatusOK, body)
}

// Server.currentWorkforce implements the current workforce operation for the Server receiver.
func (s *Server) currentWorkforce(r *http.Request) *tui.BubbleREPLWorkforceEvent {
	return s.currentWorkforceForWorkspace(s.requestWorkspaceRoot(r))
}

// Server.currentWorkforceForWorkspace implements the current workforce for workspace operation
// for the Server receiver.
func (s *Server) currentWorkforceForWorkspace(workspaceRoot string) *tui.BubbleREPLWorkforceEvent {
	if workforce := s.workforceFromLedgerRoot(workspaceRoot); workforce != nil {
		workforce = activeWorkforceEvent(workforce)
		if len(workforce.Teams) > 0 || len(workforce.Agents) > 0 {
			return workforce
		}
	}
	if s.cfg.WorkforceStatus != nil {
		if workforce := s.cfg.WorkforceStatus(); workforce != nil {
			if workforceSourceNeedsActiveFilter(workforce.Source) {
				workforce = activeWorkforceEvent(workforce)
			}
			if len(workforce.Teams) > 0 || len(workforce.Agents) > 0 {
				return workforce
			}
		}
	}
	return nil
}

func workforceSourceNeedsActiveFilter(source string) bool {
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "team_list", "work-ledger":
		return true
	default:
		return false
	}
}

// Server.workforceFromLedgerRoot implements the workforce from ledger root operation for the
// Server receiver.
func (s *Server) workforceFromLedgerRoot(workspaceRoot string) *tui.BubbleREPLWorkforceEvent {
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if workspaceRoot == "" {
		return nil
	}
	snapshot, err := currentWorkforceLedgerSnapshot(workspaceRoot)
	if err != nil {
		logger.Default().Debug("webui workforce ledger fallback failed",
			"workspace_root", workspaceRoot,
			"error", err.Error(),
		)
		return nil
	}
	if len(snapshot.Teams) == 0 && len(snapshot.Agents) == 0 {
		return nil
	}
	dto := workforceFromLedgerSnapshot(snapshot)
	if dto == nil {
		return nil
	}
	return &tui.BubbleREPLWorkforceEvent{
		Source: dto.Source,
		Teams:  append([]tui.BubbleREPLTeamStatus(nil), dto.Teams...),
		Agents: append([]tui.BubbleREPLAgentStatus(nil), dto.Agents...),
	}
}

func currentWorkforceLedgerSnapshot(workspaceRoot string) (workledger.Snapshot, error) {
	events, err := workledger.Replay(workledger.Filter{WorkspaceRoot: workspaceRoot, Limit: 100})
	if err != nil {
		return workledger.Snapshot{}, err
	}
	snapshot := workledger.Reduce(events)
	if strings.TrimSpace(snapshot.WorkspaceRoot) == "" {
		snapshot.WorkspaceRoot = workspaceRoot
	}
	return snapshot, nil
}

// Server.workforceFromTeamList implements the workforce from team list operation for the
// Server receiver.
func (s *Server) workforceFromTeamList(r *http.Request) *tui.BubbleREPLWorkforceEvent {
	return s.workforceFromTeamListRoot(s.requestWorkspaceRoot(r))
}

// Server.workforceFromTeamListRoot implements the workforce from team list root operation for
// the Server receiver.
func (s *Server) workforceFromTeamListRoot(workspaceRoot string) *tui.BubbleREPLWorkforceEvent {
	if strings.TrimSpace(workspaceRoot) == "" {
		return nil
	}
	event, err := webUITeamListWorkforce(context.Background(), workspaceRoot)
	if err != nil {
		logger.Default().Debug("webui workforce team_list fallback failed",
			"workspace_root", workspaceRoot,
			"error", err.Error(),
		)
		return nil
	}
	return event
}

// Server.handleWorkforceLedgerPrune implements the handle workforce ledger prune operation for
// the Server receiver.
func (s *Server) handleWorkforceLedgerPrune(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req struct {
		WorkspaceRoot string `json:"workspace_root,omitempty"`
		Workspace     string `json:"workspace,omitempty"`
		CWD           string `json:"cwd,omitempty"`
		TeamID        string `json:"team_id,omitempty"`
		AgentID       string `json:"agent_id,omitempty"`
		Type          string `json:"type,omitempty"`
		Before        string `json:"before,omitempty"`
		KeepLast      int    `json:"keep_last,omitempty"`
		DryRun        bool   `json:"dry_run,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	workspaceRoot := firstNonEmpty(req.WorkspaceRoot, req.Workspace, req.CWD, s.requestWorkspaceRoot(r))
	if strings.TrimSpace(workspaceRoot) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspaceRoot is required"})
		return
	}
	if abs, err := filepath.Abs(strings.TrimSpace(workspaceRoot)); err == nil {
		workspaceRoot = filepath.Clean(abs)
	} else {
		workspaceRoot = filepath.Clean(strings.TrimSpace(workspaceRoot))
	}
	var before time.Time
	if strings.TrimSpace(req.Before) != "" {
		parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(req.Before))
		if err != nil {
			parsed, err = time.Parse(time.RFC3339, strings.TrimSpace(req.Before))
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid before timestamp: %v", err)})
			return
		}
		before = parsed
	}
	result, err := workledger.Prune(workledger.PruneOptions{
		Filter: workledger.Filter{
			WorkspaceRoot: workspaceRoot,
			TeamID:        strings.TrimSpace(req.TeamID),
			AgentID:       strings.TrimSpace(req.AgentID),
			Type:          strings.TrimSpace(req.Type),
		},
		Before:   before,
		KeepLast: req.KeepLast,
		DryRun:   req.DryRun,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	filter := workledger.Filter{WorkspaceRoot: workspaceRoot, Limit: parsePositiveQueryInt(r, "limit", 500)}
	events, snapshot, err := workforceLedgerSnapshot(filter, workspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"source":         "work-ledger",
		"workspace_root": workspaceRoot,
		"path":           workledger.Default().Path(),
		"result":         result,
		"snapshot":       snapshot,
		"count":          len(events),
	})
}

// Server.handleWorkforceSnapshot implements the handle workforce snapshot operation for the
// Server receiver.
func (s *Server) handleWorkforceSnapshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	workspaceRoot := s.requestWorkspaceRoot(r)
	if strings.TrimSpace(workspaceRoot) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspaceRoot is required"})
		return
	}
	query := r.URL.Query()
	filter := workledger.Filter{
		WorkspaceRoot: workspaceRoot,
		ChatID:        firstNonEmpty(query.Get("chat_id"), query.Get("chatId"), query.Get("chat"), query.Get("session_group_id"), query.Get("sessionGroupId")),
		TeamID:        firstNonEmpty(query.Get("team_id"), query.Get("teamId"), query.Get("team")),
		AgentID:       firstNonEmpty(query.Get("agent_id"), query.Get("agentId"), query.Get("agent")),
		Type:          strings.TrimSpace(query.Get("type")),
		Limit:         parsePositiveQueryInt(r, "limit", 500),
	}
	events, snapshot, err := workforceLedgerSnapshot(filter, workspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"source":         "work-ledger",
		"workspace_root": workspaceRoot,
		"path":           workledger.Default().Path(),
		"snapshot":       snapshot,
		"events":         events,
		"count":          len(events),
	})
}

// workforceLedgerSnapshot implements the workforce ledger snapshot operation.
func workforceLedgerSnapshot(filter workledger.Filter, workspaceRoot string) ([]workledger.Event, workledger.Snapshot, error) {
	events, err := workledger.Replay(filter)
	if err != nil {
		return nil, workledger.Snapshot{}, err
	}
	if strings.TrimSpace(filter.WorkspaceRoot) != "" {
		events = appendTeamScopedLaneEvents(events, filter)
	}
	snapshot := workledger.Reduce(events)
	if strings.TrimSpace(snapshot.WorkspaceRoot) == "" {
		snapshot.WorkspaceRoot = workspaceRoot
	}
	return events, snapshot, nil
}

func appendTeamScopedLaneEvents(events []workledger.Event, filter workledger.Filter) []workledger.Event {
	teamIDs := map[string]struct{}{}
	if teamID := strings.TrimSpace(filter.TeamID); teamID != "" {
		teamIDs[teamID] = struct{}{}
	}
	for _, event := range events {
		if teamID := strings.TrimSpace(event.TeamID); teamID != "" {
			teamIDs[teamID] = struct{}{}
		}
	}
	if len(teamIDs) == 0 && strings.TrimSpace(filter.AgentID) == "" {
		return events
	}
	broadFilter := filter
	broadFilter.WorkspaceRoot = ""
	if strings.TrimSpace(filter.TeamID) == "" && strings.TrimSpace(filter.AgentID) == "" {
		broadFilter.TeamID = ""
		if broadFilter.Limit > 0 && broadFilter.Limit < 2000 {
			broadFilter.Limit = 2000
		}
	}
	candidates, err := workledger.Replay(broadFilter)
	if err != nil {
		return events
	}
	seen := make(map[string]struct{}, len(events)+len(candidates))
	for _, event := range events {
		if key := workLedgerEventDedupeKey(event); key != "" {
			seen[key] = struct{}{}
		}
	}
	for _, event := range candidates {
		if !strings.HasPrefix(strings.TrimSpace(event.Type), "lane.") {
			continue
		}
		if strings.TrimSpace(filter.AgentID) == "" {
			if _, ok := teamIDs[strings.TrimSpace(event.TeamID)]; !ok {
				continue
			}
		}
		key := workLedgerEventDedupeKey(event)
		if key != "" {
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
		}
		events = append(events, event)
	}
	sort.SliceStable(events, func(i, j int) bool {
		left, leftOK := parseWorkLedgerEventTime(events[i])
		right, rightOK := parseWorkLedgerEventTime(events[j])
		if leftOK && rightOK && !left.Equal(right) {
			return left.Before(right)
		}
		if leftOK != rightOK {
			return leftOK
		}
		return strings.TrimSpace(events[i].ID) < strings.TrimSpace(events[j].ID)
	})
	return events
}

func workLedgerEventDedupeKey(event workledger.Event) string {
	if id := strings.TrimSpace(event.ID); id != "" {
		return id
	}
	return strings.Join([]string{
		strings.TrimSpace(event.Type),
		strings.TrimSpace(event.At),
		strings.TrimSpace(event.TeamID),
		strings.TrimSpace(event.AgentID),
		strings.TrimSpace(event.Message),
	}, "\x00")
}

func parseWorkLedgerEventTime(event workledger.Event) (time.Time, bool) {
	at := strings.TrimSpace(event.At)
	if at == "" {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

// parsePositiveQueryInt implements the parse positive query int operation.
func parsePositiveQueryInt(r *http.Request, key string, fallback int) int {
	if r == nil {
		return fallback
	}
	if raw := strings.TrimSpace(r.URL.Query().Get(key)); raw != "" {
		var parsed int
		if _, err := fmt.Sscanf(raw, "%d", &parsed); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

// Server.handleWorkforceEvents implements the handle workforce events operation for the Server
// receiver.
func (s *Server) handleWorkforceEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if wantsWorkforceLedgerReplay(r) {
		s.handleWorkforceLedgerReplay(w, r)
		return
	}
	if wantsTeamMonitorEvents(r) {
		s.handleTeamMonitorEvents(w, r)
		return
	}
	if _, ok := w.(http.Flusher); !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming is not supported"})
		return
	}
	workspaceRoot := s.requestWorkspaceRoot(r)
	if strings.TrimSpace(workspaceRoot) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspaceRoot is required"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Accel-Buffering", "no")

	scope := workforceRequestScopeFromRequest(r)
	updates, unsubscribe := s.workforceHub.Subscribe(workspaceRoot)
	defer unsubscribe()
	var monitorEvents <-chan runtimepkg.TeamMonitorEvent
	var unsubscribeMonitor func()
	if s.cfg.TeamMonitorBroker != nil {
		monitorFilter := runtimepkg.TeamMonitorFilter{
			TeamID:  firstNonEmpty(r.URL.Query().Get("team_id"), r.URL.Query().Get("teamId"), r.URL.Query().Get("team")),
			AgentID: firstNonEmpty(r.URL.Query().Get("agent_id"), r.URL.Query().Get("agentId"), r.URL.Query().Get("agent")),
			LaneID:  firstNonEmpty(r.URL.Query().Get("lane_id"), r.URL.Query().Get("laneId"), r.URL.Query().Get("lane")),
		}
		monitorEvents, unsubscribeMonitor = s.cfg.TeamMonitorBroker.Subscribe(monitorFilter)
		defer unsubscribeMonitor()
	}
	if !writeSSEEvent(w, "ready", streamEvent{Type: "ready"}) {
		return
	}
	var refreshTimer *time.Timer
	var refreshC <-chan time.Time
	defer func() {
		if refreshTimer != nil {
			refreshTimer.Stop()
		}
	}()
	scheduleRefresh := func() {
		const delay = 500 * time.Millisecond
		if refreshTimer == nil {
			refreshTimer = time.NewTimer(delay)
			refreshC = refreshTimer.C
			return
		}
		if !refreshTimer.Stop() {
			select {
			case <-refreshTimer.C:
			default:
			}
		}
		refreshTimer.Reset(delay)
		refreshC = refreshTimer.C
	}
	for {
		select {
		case event, ok := <-updates:
			if !ok {
				return
			}
			if event.Workforce != nil {
				event.Workforce = filterWorkforceDTO(event.Workforce, scope)
				if event.Workforce == nil || (len(event.Workforce.Teams) == 0 && len(event.Workforce.Agents) == 0) {
					continue
				}
			}
			if !writeSSEEvent(w, event.Type, event) {
				return
			}
		case monitorEvent, ok := <-monitorEvents:
			if !ok {
				monitorEvents = nil
				continue
			}
			if event := workforceStreamEventFromTeamMonitorEvent(monitorEvent); event.Workforce != nil {
				event.Workforce = filterWorkforceDTO(event.Workforce, scope)
				if event.Workforce != nil && (len(event.Workforce.Teams) > 0 || len(event.Workforce.Agents) > 0) {
					if !writeSSEEvent(w, event.Type, event) {
						return
					}
				}
			}
			scheduleRefresh()
		case <-refreshC:
			refreshC = nil
			s.workforceHub.Notify(workspaceRoot)
		case <-r.Context().Done():
			return
		}
	}
}

// wantsWorkforceLedgerReplay implements the wants workforce ledger replay operation.
func wantsWorkforceLedgerReplay(r *http.Request) bool {
	value := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("replay")))
	return value == "1" || value == "true" || value == "json" || value == "ledger"
}

// wantsTeamMonitorEvents implements the wants team monitor events operation.
func wantsTeamMonitorEvents(r *http.Request) bool {
	value := strings.ToLower(strings.TrimSpace(firstNonEmpty(r.URL.Query().Get("monitor"), r.URL.Query().Get("team_monitor"), r.URL.Query().Get("teamMonitor"))))
	return value == "1" || value == "true" || value == "events" || value == "live"
}

// Server.handleTeamMonitorEvents implements the handle team monitor events operation for the
// Server receiver.
func (s *Server) handleTeamMonitorEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := w.(http.Flusher); !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming is not supported"})
		return
	}
	if s.cfg.TeamMonitorBroker == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "team monitor broker is not configured"})
		return
	}
	filter := runtimepkg.TeamMonitorFilter{
		TeamID:  firstNonEmpty(r.URL.Query().Get("team_id"), r.URL.Query().Get("teamId"), r.URL.Query().Get("team")),
		AgentID: firstNonEmpty(r.URL.Query().Get("agent_id"), r.URL.Query().Get("agentId"), r.URL.Query().Get("agent")),
		LaneID:  firstNonEmpty(r.URL.Query().Get("lane_id"), r.URL.Query().Get("laneId"), r.URL.Query().Get("lane")),
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Accel-Buffering", "no")

	lastSequence := parseInt64Query(r, "after_seq", parseInt64Query(r, "afterSeq", 0))
	if lastSequence > 0 {
		if replay, ok := s.cfg.TeamMonitorBroker.ReplaySince(lastSequence, filter); ok {
			for _, event := range replay {
				if !writeSSEEvent(w, event.Type, event) {
					return
				}
				lastSequence = event.Sequence
			}
		} else {
			snapshotEvent := s.cfg.TeamMonitorBroker.Publish(runtimepkg.TeamMonitorEvent{Type: runtimepkg.TeamMonitorEventSnapshotRequired})
			if !writeSSEEvent(w, snapshotEvent.Type, snapshotEvent) {
				return
			}
			lastSequence = snapshotEvent.Sequence
		}
	}

	events, unsubscribe := s.cfg.TeamMonitorBroker.Subscribe(filter)
	defer unsubscribe()
	if !writeSSEEvent(w, "ready", map[string]any{"type": "ready", "last_sequence": lastSequence}) {
		return
	}
	for {
		select {
		case event, ok := <-events:
			if !ok {
				return
			}
			if !writeSSEEvent(w, event.Type, event) {
				return
			}
		case <-r.Context().Done():
			return
		}
	}
}

// parseInt64Query implements the parse int64 query operation.
func parseInt64Query(r *http.Request, key string, fallback int64) int64 {
	if r == nil {
		return fallback
	}
	if raw := strings.TrimSpace(r.URL.Query().Get(key)); raw != "" {
		var parsed int64
		if _, err := fmt.Sscanf(raw, "%d", &parsed); err == nil {
			return parsed
		}
	}
	return fallback
}

// Server.handleWorkforceLedgerReplay implements the handle workforce ledger replay operation
// for the Server receiver.
func (s *Server) handleWorkforceLedgerReplay(w http.ResponseWriter, r *http.Request) {
	workspaceRoot := s.requestWorkspaceRoot(r)
	if strings.TrimSpace(workspaceRoot) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "workspaceRoot is required"})
		return
	}
	query := r.URL.Query()
	filter := workledger.Filter{
		WorkspaceRoot: workspaceRoot,
		ChatID:        firstNonEmpty(query.Get("chat_id"), query.Get("chatId"), query.Get("chat"), query.Get("session_group_id"), query.Get("sessionGroupId")),
		TeamID:        firstNonEmpty(query.Get("team_id"), query.Get("teamId"), query.Get("team")),
		AgentID:       firstNonEmpty(query.Get("agent_id"), query.Get("agentId"), query.Get("agent")),
		Type:          strings.TrimSpace(query.Get("type")),
		Limit:         parsePositiveQueryInt(r, "limit", 500),
	}
	events, snapshot, err := workforceLedgerSnapshot(filter, workspaceRoot)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"source":         "work-ledger",
		"workspace_root": workspaceRoot,
		"events":         events,
		"snapshot":       snapshot,
	})
}

// workforceStreamEventFromTeamMonitorEvent converts a live team-monitor lane event into the
// same workforce SSE shape Flutter already consumes. This gives subscribed chats immediate
// child-agent activity updates even before the durable team_status/team_list snapshot catches up.
func workforceStreamEventFromTeamMonitorEvent(event runtimepkg.TeamMonitorEvent) streamEvent {
	teamID := strings.TrimSpace(event.TeamID)
	agentID := strings.TrimSpace(event.AgentID)
	if teamID == "" && agentID == "" {
		return streamEvent{}
	}
	payload := event.Payload
	activity := strings.TrimSpace(stringFromAny(payload["activity"]))
	message := strings.TrimSpace(stringFromAny(payload["message"]))
	if activity == "" {
		activity = message
	}
	status := strings.TrimSpace(stringFromAny(payload["status"]))
	if status == "" {
		switch event.Type {
		case runtimepkg.TeamMonitorEventTeamCompleted, runtimepkg.TeamMonitorEventAgentCompleted:
			status = "completed"
		case runtimepkg.TeamMonitorEventTeamFailed, runtimepkg.TeamMonitorEventTeamCancelled, runtimepkg.TeamMonitorEventAgentFailed:
			status = "failed"
		case runtimepkg.TeamMonitorEventTeamStarted, runtimepkg.TeamMonitorEventTeamStatusChanged, runtimepkg.TeamMonitorEventTeamSummaryUpdated,
			runtimepkg.TeamMonitorEventAgentStarted, runtimepkg.TeamMonitorEventAgentActivityChanged, runtimepkg.TeamMonitorEventAgentToolStarted:
			status = "running"
		}
	}
	laneEventName := strings.TrimSpace(stringFromAny(payload["event"]))
	if laneEventName == "" {
		laneEventName = strings.TrimSpace(event.Type)
	}
	laneEvent := tui.BubbleREPLLaneEvent{
		Name:   laneEventName,
		At:     event.Timestamp.UTC().Format(time.RFC3339),
		Detail: firstNonEmpty(message, activity),
	}
	if event.Timestamp.IsZero() {
		laneEvent.At = time.Now().UTC().Format(time.RFC3339)
	}
	team := tui.BubbleREPLTeamStatus{
		TeamID:     teamID,
		Name:       strings.TrimSpace(stringFromAny(payload["name"])),
		Status:     firstNonEmpty(status, "running"),
		Summary:    tui.BubbleREPLTeamSummary{Running: 1},
		AgentCount: 0,
	}
	if agentID != "" {
		agent := tui.BubbleREPLAgentStatus{
			AgentID:  agentID,
			TeamID:   teamID,
			Name:     strings.TrimSpace(stringFromAny(payload["name"])),
			Status:   status,
			Activity: activity,
			LaneEvents: []tui.BubbleREPLLaneEvent{
				laneEvent,
			},
		}
		team.Agents = []tui.BubbleREPLAgentStatus{agent}
		team.AgentCount = 1
	}
	if status == "completed" {
		team.Status = "completed"
		team.Summary = tui.BubbleREPLTeamSummary{Completed: 1}
	} else if status == "failed" {
		team.Status = "failed"
		team.Summary = tui.BubbleREPLTeamSummary{Failed: 1}
	}
	return streamEvent{Type: "workforce", Workforce: &workforceDTO{Source: "team-monitor", Teams: []tui.BubbleREPLTeamStatus{team}}}
}

func stringFromAny(value any) string {
	s, _ := value.(string)
	return s
}

// workforcePubSub.Subscribe implements the subscribe operation for the workforcePubSub receiver.
func (h *workforcePubSub) Subscribe(workspaceRoot string) (<-chan streamEvent, func()) {
	if h == nil {
		ch := make(chan streamEvent)
		close(ch)
		return ch, func() {}
	}
	key := filepath.Clean(strings.TrimSpace(workspaceRoot))
	ch := make(chan streamEvent, 16)
	h.mu.Lock()
	topic := h.topics[key]
	if topic == nil {
		topic = &workforceTopic{
			workspaceRoot:  key,
			subscribers:    make(map[chan streamEvent]struct{}),
			wake:           make(chan struct{}, 1),
			completedTeams: make(map[string]string),
		}
		h.topics[key] = topic
	}
	topic.subscribers[ch] = struct{}{}
	if topic.cancel == nil {
		ctx, cancel := context.WithCancel(context.Background())
		topic.cancel = cancel
		go h.runTopic(ctx, key)
	}
	h.mu.Unlock()
	unsubscribe := func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		topic := h.topics[key]
		if topic == nil {
			return
		}
		delete(topic.subscribers, ch)
		if len(topic.subscribers) == 0 {
			if topic.cancel != nil {
				topic.cancel()
			}
			delete(h.topics, key)
		}
	}
	return ch, unsubscribe
}

// workforcePubSub.runTopic implements the run topic operation for the workforcePubSub receiver.
func (h *workforcePubSub) runTopic(ctx context.Context, key string) {
	h.publishCurrent(key)
	interval := workforcePubSubInterval
	if interval <= 0 {
		interval = 2 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			h.publishCurrent(key)
		case <-h.topicWake(key):
			h.publishCurrent(key)
		case <-ctx.Done():
			return
		}
	}
}

// workforcePubSub.Notify wakes active subscribers for a workspace so they can publish a
// fresh snapshot immediately instead of waiting for the polling interval.
func (h *workforcePubSub) Notify(workspaceRoot string) {
	if h == nil {
		return
	}
	key := filepath.Clean(strings.TrimSpace(workspaceRoot))
	h.mu.Lock()
	topic := h.topics[key]
	h.mu.Unlock()
	if topic == nil || topic.wake == nil {
		return
	}
	select {
	case topic.wake <- struct{}{}:
	default:
	}
}

// workforcePubSub.topicWake returns the wake channel for a topic, or nil when the topic has
// already been removed. A nil channel disables that select case.
func (h *workforcePubSub) topicWake(key string) <-chan struct{} {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if topic := h.topics[key]; topic != nil {
		return topic.wake
	}
	return nil
}

// workforcePubSub.publishCurrent implements the publish current operation for the
// workforcePubSub receiver.
func (h *workforcePubSub) publishCurrent(key string) {
	h.mu.Lock()
	topic := h.topics[key]
	h.mu.Unlock()
	if topic == nil || h.provider == nil {
		return
	}
	workforce := h.provider(topic.workspaceRoot)
	if workforce == nil || (len(workforce.Teams) == 0 && len(workforce.Agents) == 0) {
		return
	}
	dto := workforceFromTUI(*workforce)
	payload, err := json.Marshal(dto)
	if err != nil {
		return
	}
	fingerprint := string(payload)
	h.mu.Lock()
	topic = h.topics[key]
	if topic == nil || topic.lastKey == fingerprint {
		h.mu.Unlock()
		return
	}
	topic.lastKey = fingerprint
	completedTeams := h.markNewCompletedTeamsLocked(topic, workforce.Teams)
	subscribers := make([]chan streamEvent, 0, len(topic.subscribers))
	for ch := range topic.subscribers {
		subscribers = append(subscribers, ch)
	}
	h.mu.Unlock()
	event := streamEvent{Type: "workforce", Workforce: dto}
	for _, team := range completedTeams {
		if h.onCompleted != nil {
			h.onCompleted(topic.workspaceRoot, team)
		}
	}
	for _, ch := range subscribers {
		select {
		case ch <- event:
		default:
		}
	}
}

// workforcePubSub.markNewCompletedTeamsLocked implements the mark new completed teams locked
// operation for the workforcePubSub receiver.
func (h *workforcePubSub) markNewCompletedTeamsLocked(topic *workforceTopic, teams []tui.BubbleREPLTeamStatus) []tui.BubbleREPLTeamStatus {
	if h == nil || topic == nil {
		return nil
	}
	if topic.completedTeams == nil {
		topic.completedTeams = make(map[string]string)
	}
	completed := make([]tui.BubbleREPLTeamStatus, 0)
	for _, team := range teams {
		team = normalizeCompletedWorkforceTeam(team)
		if team.TeamID == "" || !workforceTeamComplete(team) {
			continue
		}
		fingerprint := workforceTeamCompletionFingerprint(team)
		if topic.completedTeams[team.TeamID] == fingerprint {
			continue
		}
		topic.completedTeams[team.TeamID] = fingerprint
		completed = append(completed, team)
	}
	return completed
}

// normalizeCompletedWorkforceTeam implements the normalize completed workforce team operation.
func normalizeCompletedWorkforceTeam(team tui.BubbleREPLTeamStatus) tui.BubbleREPLTeamStatus {
	team.TeamID = strings.TrimSpace(team.TeamID)
	team.Name = strings.TrimSpace(team.Name)
	team.Status = strings.ToLower(strings.TrimSpace(team.Status))
	agents := make([]tui.BubbleREPLAgentStatus, 0, len(team.Agents))
	summary := tui.BubbleREPLTeamSummary{}
	for _, agent := range team.Agents {
		agent.AgentID = strings.TrimSpace(agent.AgentID)
		agent.Name = strings.TrimSpace(agent.Name)
		agent.Status = strings.ToLower(strings.TrimSpace(agent.Status))
		agent.Activity = strings.TrimSpace(agent.Activity)
		agent.Responsibility = strings.TrimSpace(agent.Responsibility)
		agent.Model = strings.TrimSpace(agent.Model)
		agent.Provider = strings.TrimSpace(agent.Provider)
		agent.WorkspaceMode = strings.TrimSpace(agent.WorkspaceMode)
		agent.OutputFile = strings.TrimSpace(agent.OutputFile)
		agent.ManifestFile = strings.TrimSpace(agent.ManifestFile)
		agent.Error = strings.TrimSpace(agent.Error)
		agent.Blocker = strings.TrimSpace(agent.Blocker)
		agent.DerivedState = strings.TrimSpace(agent.DerivedState)
		agent.ResultSummary = strings.TrimSpace(agent.ResultSummary)
		if agent.AgentID == "" {
			continue
		}
		if agent.Error != "" {
			agent.Status = "failed"
		} else if agent.Status == "" && agent.DerivedState != "" {
			agent.Status = strings.ToLower(strings.TrimSpace(agent.DerivedState))
		}
		if agent.Status == "" {
			agent.Status = "unknown"
		}
		agents = append(agents, agent)
		switch agent.Status {
		case "completed", "complete", "done":
			summary.Completed++
		case "failed", "error":
			summary.Failed++
		case "running", "working", "in_progress", "active", "created", "queued", "pending", "waiting":
			summary.Running++
		default:
			summary.Unknown++
		}
	}
	team.Agents = agents
	if team.AgentCount <= 0 {
		team.AgentCount = len(agents)
	}
	if team.Summary == (tui.BubbleREPLTeamSummary{}) && len(agents) > 0 {
		team.Summary = summary
	}
	if team.Status == "" && len(agents) > 0 {
		switch {
		case summary.Failed > 0:
			team.Status = "failed"
		case summary.Completed == len(agents):
			team.Status = "completed"
		case summary.Running > 0:
			team.Status = "running"
		default:
			team.Status = "unknown"
		}
	}
	return team
}

// workforceTeamComplete implements the workforce team complete operation.
func workforceTeamComplete(team tui.BubbleREPLTeamStatus) bool {
	switch strings.ToLower(strings.TrimSpace(team.Orchestration.Status)) {
	case "waiting", "recovering", "merging", "verifying", "synthesizing":
		return false
	}
	switch strings.ToLower(strings.TrimSpace(team.Status)) {
	case "completed", "complete", "done", "failed", "error":
		return true
	}
	if len(team.Agents) == 0 {
		return false
	}
	for _, agent := range team.Agents {
		status := strings.ToLower(strings.TrimSpace(agent.Status))
		if status != "completed" && status != "complete" && status != "done" && status != "failed" && status != "error" {
			return false
		}
	}
	return true
}

// workforceTeamCompletionFingerprint implements the workforce team completion fingerprint operation.
func workforceTeamCompletionFingerprint(team tui.BubbleREPLTeamStatus) string {
	parts := []string{team.TeamID, team.Status, fmt.Sprint(len(team.Agents))}
	parts = append(parts,
		team.Orchestration.Status,
		team.Orchestration.CurrentActivity,
		team.Orchestration.ResultSummary,
		team.Orchestration.ResultFile,
		team.Orchestration.Error,
		team.Orchestration.Verification,
		fmt.Sprint(team.Orchestration.MergedCount),
		fmt.Sprint(team.Orchestration.SkippedCount),
	)
	for _, agent := range team.Agents {
		parts = append(parts, agent.AgentID, agent.Status, agent.ResultSummary, agent.OutputFile, agent.ManifestFile, agent.Error)
	}
	return strings.Join(parts, "\x00")
}

// Server.handleTurnStop implements the handle turn stop operation for the Server receiver.
func (s *Server) handleTurnStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req turnStopRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}
	chatID := strings.TrimSpace(req.ChatID)
	if chatID == "" {
		chatID = "default"
	}
	workspaceRoot := firstNonEmpty(strings.TrimSpace(req.WorkspaceRoot), s.requestWorkspaceRoot(r))
	if s.cancelTurn(chatID, workspaceRoot) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "stopping"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "not_running"})
}

// Server.beginTurnContext implements the begin turn context operation for the Server receiver.
func (s *Server) beginTurnContext(parent context.Context, chatID string) (context.Context, func()) {
	key := turnContextKey(chatID, "")
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancelCause(parent)

	s.turnCancelMu.Lock()
	s.nextTurnID++
	turnID := s.nextTurnID
	s.activeTurns[key] = activeTurn{ID: turnID, Cancel: cancel, ChatID: chatID, StartedAt: time.Now()}
	s.turnCancelMu.Unlock()

	finish := func() {
		cancel(nil)
		s.turnCancelMu.Lock()
		if current, ok := s.activeTurns[key]; ok && current.ID == turnID {
			delete(s.activeTurns, key)
		}
		s.turnCancelMu.Unlock()
	}
	return ctx, finish
}

// Server.finishChatTurn implements the finish chat turn operation for the Server receiver.
func (s *Server) finishChatTurn(chatID string, workspaceRoot string, turnID uint64) {
	key := turnContextKey(chatID, workspaceRoot)
	s.turnCancelMu.Lock()
	if current, ok := s.activeTurns[key]; ok && current.ID == turnID {
		current.Cancel = nil
		s.activeTurns[key] = current
	}
	s.turnCancelMu.Unlock()

	retention := turnStreamReplayRetention
	if retention <= 0 {
		return
	}
	time.AfterFunc(retention, func() {
		s.turnCancelMu.Lock()
		if current, ok := s.activeTurns[key]; ok && current.ID == turnID && current.Cancel == nil {
			delete(s.activeTurns, key)
		}
		s.turnCancelMu.Unlock()
	})
}

// Server.cancelTurn implements the cancel turn operation for the Server receiver.
func (s *Server) cancelTurn(chatID string, workspaceRoot string) bool {
	key := turnContextKey(chatID, workspaceRoot)
	s.turnCancelMu.Lock()
	turn, ok := s.activeTurns[key]
	if ok && turn.Cancel != nil {
		delete(s.activeTurns, key)
	}
	s.turnCancelMu.Unlock()
	if !ok || turn.Cancel == nil {
		logger.Default().Info("webui.chat_turn_stop_missed", "chat_id", chatID, "cwd", workspaceRoot)
		return false
	}
	logger.Default().Info("webui.chat_turn_stop_requested",
		"chat_id", chatID,
		"turn_id", turn.ID,
		"cwd", turn.CWD,
		"duration_ms", time.Since(turn.StartedAt).Milliseconds(),
	)
	turn.Cancel(errTurnStoppedByUser)
	return true
}

// turnContextKey implements the turn context key operation.
func turnContextKey(chatID string, workspaceRoot string) string {
	chatKey := strings.TrimSpace(chatID)
	if chatKey == "" {
		chatKey = "default"
	}
	rootKey := strings.TrimSpace(workspaceRoot)
	if rootKey == "" {
		return chatKey
	}
	return rootKey + "\x00" + chatKey
}

func turnContextCause(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if cause := context.Cause(ctx); cause != nil {
		return cause.Error()
	}
	if err := ctx.Err(); err != nil {
		return err.Error()
	}
	return ""
}

// startTurnStreamHeartbeat implements the start turn stream heartbeat operation.
func startTurnStreamHeartbeat(ctx context.Context, writer *streamWriter, started time.Time) func() {
	interval := turnStreamHeartbeatInterval
	if interval <= 0 {
		return func() {}
	}
	done := make(chan struct{})
	var once sync.Once
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				writer.Write(streamEvent{
					Type:       "heartbeat",
					DurationMS: time.Since(started).Milliseconds(),
				})
			case <-done:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	return func() {
		once.Do(func() {
			close(done)
		})
	}
}

// startTurnHubHeartbeat implements the start turn hub heartbeat operation.
func startTurnHubHeartbeat(ctx context.Context, hub *turnEventHub, started time.Time) func() {
	interval := turnStreamHeartbeatInterval
	if interval <= 0 || hub == nil {
		return func() {}
	}
	done := make(chan struct{})
	var once sync.Once
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				hub.Publish(streamEvent{
					Type:       "heartbeat",
					DurationMS: time.Since(started).Milliseconds(),
				})
			case <-done:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	return func() {
		once.Do(func() {
			close(done)
		})
	}
}

// Server.handleAsk implements the handle ask operation for the Server receiver.
func (s *Server) handleAsk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/ask/")
	if strings.TrimSpace(id) == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ask id is required"})
		return
	}
	var req askRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return
	}

	s.askMu.Lock()
	pending, ok := s.asks[id]
	if ok {
		delete(s.asks, id)
	}
	s.askMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "ask prompt is no longer pending"})
		return
	}

	select {
	case pending.Reply <- req.Answer:
		writeJSON(w, http.StatusOK, map[string]string{"status": "answered"})
	case <-time.After(5 * time.Second):
		writeJSON(w, http.StatusGatewayTimeout, map[string]string{"error": "timed out sending answer"})
	}
}

// Server.convertStreamEvent implements the convert stream event operation for the Server receiver.
func (s *Server) convertStreamEvent(event tui.BubbleREPLStreamEvent) []streamEvent {
	chatID := strings.TrimSpace(event.ChatID)
	events := make([]streamEvent, 0, 8)
	add := func(event streamEvent) {
		if event.ChatID == "" {
			event.ChatID = chatID
		}
		events = append(events, event)
	}
	if event.Text != "" {
		add(streamEvent{Type: "text", Text: event.Text})
	}
	if event.Reasoning != "" {
		add(streamEvent{Type: "reasoning", Reasoning: event.Reasoning})
	}
	if strings.TrimSpace(event.Status) != "" {
		add(streamEvent{Type: "status", Status: strings.TrimSpace(event.Status)})
	}
	if event.FinishReason != "" {
		add(streamEvent{Type: "finish", FinishReason: event.FinishReason})
	}
	if event.Tool != nil {
		add(streamEvent{Type: "tool", Tool: toolFromTUI(*event.Tool)})
	}
	if event.Ask != nil {
		askID := s.registerAsk(event.Ask.Reply)
		add(streamEvent{Type: "ask", Ask: &askDTO{
			ID:       askID,
			Question: event.Ask.Question,
			Options:  append([]string(nil), event.Ask.Options...),
			Multiple: event.Ask.Multiple,
		}})
	}
	if event.ContextWindow != nil {
		context := contextFromTUI(*event.ContextWindow)
		add(streamEvent{Type: "context", Context: &context})
	}
	if event.TokenSpeed != nil {
		add(streamEvent{Type: "token_speed", TokenSpeed: tokenSpeedFromTUI(*event.TokenSpeed)})
	}
	if event.Compaction != nil {
		add(streamEvent{Type: "compaction", Compaction: compactionFromTUI(*event.Compaction)})
	}
	if event.Workforce != nil {
		add(streamEvent{Type: "workforce", Workforce: workforceFromTUI(*event.Workforce)})
	}
	if event.Provider != nil {
		add(streamEvent{Type: "provider", Provider: providerFromTUI(event.Provider)})
	}
	if event.AutoByTaste != nil {
		s.publishAutoByTastetatusToSubscribers(*event.AutoByTaste)
		add(streamEvent{Type: "AutoByTaste_state_changed", AutoByTaste: event.AutoByTaste})
	}
	return events
}

// Server.registerAsk implements the register ask operation for the Server receiver.
func (s *Server) registerAsk(reply chan<- string) string {
	s.askMu.Lock()
	defer s.askMu.Unlock()
	s.nextAskID++
	id := fmt.Sprintf("ask-%d", s.nextAskID)
	s.asks[id] = pendingAsk{Reply: reply}
	return id
}

func turnLogTextPreview(text string, maxRunes int) string {
	trimmed := strings.TrimSpace(strings.Join(strings.Fields(text), " "))
	if trimmed == "" || maxRunes <= 0 {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes]) + "..."
}
