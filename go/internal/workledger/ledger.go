// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package workledger

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Event is a durable append-only work lifecycle record.
type Event struct {
	ID            string         `json:"id"`
	Type          string         `json:"type"`
	At            string         `json:"at"`
	WorkspaceRoot string         `json:"workspace_root,omitempty"`
	TeamID        string         `json:"team_id,omitempty"`
	AgentID       string         `json:"agent_id,omitempty"`
	TaskID        string         `json:"task_id,omitempty"`
	Status        string         `json:"status,omitempty"`
	Message       string         `json:"message,omitempty"`
	Data          map[string]any `json:"data,omitempty"`
}

// Filter constrains event replay.
type Filter struct {
	WorkspaceRoot string
	ChatID        string
	TeamID        string
	AgentID       string
	Type          string
	After         time.Time
	Limit         int
}

// PruneOptions controls safe work-ledger compaction.
type PruneOptions struct {
	Filter   Filter
	Before   time.Time
	KeepLast int
	DryRun   bool
}

// PruneResult summarizes a ledger compaction attempt.
type PruneResult struct {
	Path          string `json:"path"`
	OriginalCount int    `json:"original_count"`
	RetainedCount int    `json:"retained_count"`
	PrunedCount   int    `json:"pruned_count"`
	DryRun        bool   `json:"dry_run"`
}

// Ledger appends and replays JSONL work events.
type Ledger struct {
	path string
	mu   sync.Mutex
}

var defaultLedger = New(DefaultPath())

// Default returns the process-wide ledger.
func Default() *Ledger { return defaultLedger }

// SetDefaultForTest replaces the process-wide ledger and returns a restore function.
func SetDefaultForTest(ledger *Ledger) func() {
	previous := defaultLedger
	if ledger == nil {
		ledger = New(DefaultPath())
	}
	defaultLedger = ledger
	return func() { defaultLedger = previous }
}

// DefaultPath returns ~/.tastecode/work-ledger/events.jsonl.
func DefaultPath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".tastecode", "work-ledger", "events.jsonl")
}

// New creates a ledger backed by path.
func New(path string) *Ledger { return &Ledger{path: strings.TrimSpace(path)} }

// Path returns the ledger JSONL file path.
func (l *Ledger) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

// Append writes one event as a JSON line.
func (l *Ledger) Append(event Event) (Event, error) {
	if l == nil || strings.TrimSpace(l.path) == "" {
		return Event{}, fmt.Errorf("work ledger path is not configured")
	}
	event = normalizeEvent(event)
	line, err := json.Marshal(event)
	if err != nil {
		return Event{}, fmt.Errorf("marshal work ledger event: %w", err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(l.path), 0755); err != nil {
		return Event{}, fmt.Errorf("create work ledger dir: %w", err)
	}
	file, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return Event{}, fmt.Errorf("open work ledger: %w", err)
	}
	defer file.Close()
	if _, err := file.Write(append(line, '\n')); err != nil {
		return Event{}, fmt.Errorf("append work ledger event: %w", err)
	}
	return event, nil
}

// Append writes to the default ledger.
func Append(event Event) (Event, error) { return Default().Append(event) }

// Replay reads matching events in file order. Invalid lines are skipped.
func (l *Ledger) Replay(filter Filter) ([]Event, error) {
	if l == nil || strings.TrimSpace(l.path) == "" {
		return nil, fmt.Errorf("work ledger path is not configured")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	file, err := os.Open(l.path)
	if err != nil {
		if os.IsNotExist(err) {
			return []Event{}, nil
		}
		return nil, fmt.Errorf("open work ledger: %w", err)
	}
	defer file.Close()
	return replayFromReader(file, filter)
}

// Replay reads matching events from the default ledger.
func Replay(filter Filter) ([]Event, error) { return Default().Replay(filter) }

// replayFromReader implements the replay from reader operation.
func replayFromReader(reader io.Reader, filter Filter) ([]Event, error) {
	filter.WorkspaceRoot = filepath.Clean(strings.TrimSpace(filter.WorkspaceRoot))
	if filter.WorkspaceRoot == "." {
		filter.WorkspaceRoot = ""
	}
	filter.ChatID = strings.TrimSpace(filter.ChatID)
	filter.TeamID = strings.TrimSpace(filter.TeamID)
	filter.AgentID = strings.TrimSpace(filter.AgentID)
	filter.Type = strings.TrimSpace(filter.Type)
	matches := []Event{}
	scanner := bufio.NewScanner(reader)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var event Event
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			continue
		}
		if !matchEvent(event, filter) {
			continue
		}
		matches = append(matches, event)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan work ledger: %w", err)
	}
	if filter.Limit > 0 && len(matches) > filter.Limit {
		matches = matches[len(matches)-filter.Limit:]
	}
	return matches, nil
}

// matchEvent implements the match event operation.
func matchEvent(event Event, filter Filter) bool {
	if filter.WorkspaceRoot != "" && filepath.Clean(strings.TrimSpace(event.WorkspaceRoot)) != filter.WorkspaceRoot {
		return false
	}
	if filter.ChatID != "" && eventChatID(event) != filter.ChatID {
		return false
	}
	if filter.TeamID != "" && strings.TrimSpace(event.TeamID) != filter.TeamID {
		return false
	}
	if filter.AgentID != "" && strings.TrimSpace(event.AgentID) != filter.AgentID {
		return false
	}
	if filter.Type != "" && strings.TrimSpace(event.Type) != filter.Type {
		return false
	}
	if !filter.After.IsZero() {
		at, ok := eventTime(event)
		if ok && !at.After(filter.After) {
			return false
		}
	}
	return true
}

// eventChatID returns the chat/session identifier attached to a work-ledger event.
func eventChatID(event Event) string {
	if len(event.Data) == 0 {
		return ""
	}
	for _, key := range []string{"chat_id", "chatId", "session_group_id", "sessionGroupId", "session_id", "sessionId"} {
		if value := strings.TrimSpace(fmt.Sprint(event.Data[key])); value != "" && value != "<nil>" {
			return value
		}
	}
	return ""
}

// normalizeEvent implements the normalize event operation.
func normalizeEvent(event Event) Event {
	now := time.Now().UTC()
	if strings.TrimSpace(event.At) == "" {
		event.At = now.Format(time.RFC3339Nano)
	}
	if strings.TrimSpace(event.ID) == "" {
		event.ID = fmt.Sprintf("evt_%d", now.UnixNano())
	}
	event.Type = strings.TrimSpace(event.Type)
	if event.Type == "" {
		event.Type = "event"
	}
	event.WorkspaceRoot = strings.TrimSpace(event.WorkspaceRoot)
	if event.WorkspaceRoot != "" {
		if abs, err := filepath.Abs(event.WorkspaceRoot); err == nil {
			event.WorkspaceRoot = filepath.Clean(abs)
		} else {
			event.WorkspaceRoot = filepath.Clean(event.WorkspaceRoot)
		}
	}
	event.TeamID = strings.TrimSpace(event.TeamID)
	event.AgentID = strings.TrimSpace(event.AgentID)
	event.TaskID = strings.TrimSpace(event.TaskID)
	event.Status = strings.TrimSpace(event.Status)
	event.Message = strings.TrimSpace(event.Message)
	if len(event.Data) == 0 {
		event.Data = nil
	} else {
		// Make test output deterministic for nested maps that callers marshal later.
		keys := make([]string, 0, len(event.Data))
		for k := range event.Data {
			keys = append(keys, k)
		}
		sort.Strings(keys)
	}
	return event
}

// Prune rewrites the ledger after removing events that match opts.Filter and
// retention constraints. Callers must provide either Before or KeepLast to avoid
// accidental full-ledger deletion. Invalid JSONL rows are ignored during prune,
// matching Replay semantics.
func (l *Ledger) Prune(opts PruneOptions) (PruneResult, error) {
	if l == nil || strings.TrimSpace(l.path) == "" {
		return PruneResult{}, fmt.Errorf("work ledger path is not configured")
	}
	if opts.KeepLast < 0 {
		return PruneResult{}, fmt.Errorf("keep_last must be non-negative")
	}
	if opts.Before.IsZero() && opts.KeepLast == 0 {
		return PruneResult{}, fmt.Errorf("prune requires before or keep_last")
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	file, err := os.Open(l.path)
	if err != nil {
		if os.IsNotExist(err) {
			return PruneResult{Path: l.path, DryRun: opts.DryRun}, nil
		}
		return PruneResult{}, fmt.Errorf("open work ledger: %w", err)
	}
	events, err := readValidEvents(file)
	closeErr := file.Close()
	if err != nil {
		return PruneResult{}, err
	}
	if closeErr != nil {
		return PruneResult{}, fmt.Errorf("close work ledger: %w", closeErr)
	}

	keepProtected := map[int]struct{}{}
	if opts.KeepLast > 0 {
		matching := []int{}
		for i, event := range events {
			if matchEvent(event, opts.Filter) {
				matching = append(matching, i)
			}
		}
		start := len(matching) - opts.KeepLast
		if start < 0 {
			start = 0
		}
		for _, idx := range matching[start:] {
			keepProtected[idx] = struct{}{}
		}
	}

	retained := make([]Event, 0, len(events))
	for i, event := range events {
		prune := matchEvent(event, opts.Filter)
		if prune && !opts.Before.IsZero() {
			at, ok := eventTime(event)
			prune = ok && at.Before(opts.Before)
		}
		if _, protected := keepProtected[i]; protected {
			prune = false
		}
		if !prune {
			retained = append(retained, event)
		}
	}
	result := PruneResult{
		Path:          l.path,
		OriginalCount: len(events),
		RetainedCount: len(retained),
		PrunedCount:   len(events) - len(retained),
		DryRun:        opts.DryRun,
	}
	if opts.DryRun || result.PrunedCount == 0 {
		return result, nil
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0755); err != nil {
		return PruneResult{}, fmt.Errorf("create work ledger dir: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(l.path), ".events-*.jsonl")
	if err != nil {
		return PruneResult{}, fmt.Errorf("create work ledger temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	writer := bufio.NewWriter(tmp)
	for _, event := range retained {
		line, err := json.Marshal(event)
		if err != nil {
			_ = tmp.Close()
			return PruneResult{}, fmt.Errorf("marshal retained work ledger event: %w", err)
		}
		line = append(line, '\n')
		if _, err := writer.Write(line); err != nil {
			_ = tmp.Close()
			return PruneResult{}, fmt.Errorf("write retained work ledger event: %w", err)
		}
	}
	if err := writer.Flush(); err != nil {
		_ = tmp.Close()
		return PruneResult{}, fmt.Errorf("flush work ledger temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return PruneResult{}, fmt.Errorf("close work ledger temp file: %w", err)
	}
	if err := os.Rename(tmpPath, l.path); err != nil {
		return PruneResult{}, fmt.Errorf("replace work ledger: %w", err)
	}
	cleanup = false
	return result, nil
}

// Prune rewrites the default ledger using retention constraints.
func Prune(opts PruneOptions) (PruneResult, error) { return Default().Prune(opts) }

// readValidEvents implements the read valid events operation.
func readValidEvents(reader io.Reader) ([]Event, error) {
	events := []Event{}
	scanner := bufio.NewScanner(reader)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var event Event
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			continue
		}
		events = append(events, event)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan work ledger: %w", err)
	}
	return events, nil
}

// eventTime implements the event time operation.
func eventTime(event Event) (time.Time, bool) {
	at, err := time.Parse(time.RFC3339Nano, event.At)
	if err != nil {
		at, err = time.Parse(time.RFC3339, event.At)
	}
	return at, err == nil
}
