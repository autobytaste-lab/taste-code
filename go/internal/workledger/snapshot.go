// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package workledger

import (
	"sort"
	"strings"
)

// Snapshot is the reduced current-state view of a work ledger replay.
type Snapshot struct {
	WorkspaceRoot string          `json:"workspace_root,omitempty"`
	Teams         []TeamSnapshot  `json:"teams"`
	Agents        []AgentSnapshot `json:"agents"`
	Counts        SnapshotCounts  `json:"counts"`
	LastEventID   string          `json:"last_event_id,omitempty"`
	LastEventAt   string          `json:"last_event_at,omitempty"`
}

// SnapshotCounts summarizes reduced ledger state.
type SnapshotCounts struct {
	Events int `json:"events"`
	Teams  int `json:"teams"`
	Agents int `json:"agents"`
}

// TeamSnapshot is the latest known state for a team.
type TeamSnapshot struct {
	TeamID        string         `json:"team_id"`
	WorkspaceRoot string         `json:"workspace_root,omitempty"`
	Status        string         `json:"status,omitempty"`
	Name          string         `json:"name,omitempty"`
	TaskCount     int            `json:"task_count,omitempty"`
	AgentCount    int            `json:"agent_count,omitempty"`
	TaskIDs       []string       `json:"task_ids,omitempty"`
	AgentIDs      []string       `json:"agent_ids,omitempty"`
	Message       string         `json:"message,omitempty"`
	LastEventType string         `json:"last_event_type,omitempty"`
	LastEventID   string         `json:"last_event_id,omitempty"`
	UpdatedAt     string         `json:"updated_at,omitempty"`
	Data          map[string]any `json:"data,omitempty"`
}

// AgentSnapshot is the latest known state for an agent lane.
type AgentSnapshot struct {
	AgentID       string         `json:"agent_id"`
	TeamID        string         `json:"team_id,omitempty"`
	WorkspaceRoot string         `json:"workspace_root,omitempty"`
	Status        string         `json:"status,omitempty"`
	Name          string         `json:"name,omitempty"`
	TaskID        string         `json:"task_id,omitempty"`
	Message       string         `json:"message,omitempty"`
	LastEventType string         `json:"last_event_type,omitempty"`
	LastEventID   string         `json:"last_event_id,omitempty"`
	UpdatedAt     string         `json:"updated_at,omitempty"`
	Data          map[string]any `json:"data,omitempty"`
}

// Reduce builds a latest-state snapshot from events in replay order.
func Reduce(events []Event) Snapshot {
	snapshot := Snapshot{
		Teams:  []TeamSnapshot{},
		Agents: []AgentSnapshot{},
		Counts: SnapshotCounts{Events: len(events)},
	}
	teams := make(map[string]*TeamSnapshot)
	agents := make(map[string]*AgentSnapshot)
	teamOrder := make([]string, 0)
	agentOrder := make([]string, 0)
	for _, event := range events {
		if strings.TrimSpace(snapshot.WorkspaceRoot) == "" && strings.TrimSpace(event.WorkspaceRoot) != "" {
			snapshot.WorkspaceRoot = strings.TrimSpace(event.WorkspaceRoot)
		}
		snapshot.LastEventID = strings.TrimSpace(event.ID)
		snapshot.LastEventAt = strings.TrimSpace(event.At)

		teamID := strings.TrimSpace(event.TeamID)
		if teamID != "" && !strings.HasPrefix(strings.TrimSpace(event.Type), "lane.") {
			team := teams[teamID]
			if team == nil {
				team = &TeamSnapshot{TeamID: teamID}
				teams[teamID] = team
				teamOrder = append(teamOrder, teamID)
			}
			applyTeamEvent(team, event)
		}

		agentID := strings.TrimSpace(event.AgentID)
		if agentID != "" {
			agent := agents[agentID]
			if agent == nil {
				agent = &AgentSnapshot{AgentID: agentID}
				agents[agentID] = agent
				agentOrder = append(agentOrder, agentID)
			}
			applyAgentEvent(agent, event)
		}
	}
	for _, teamID := range teamOrder {
		if team := teams[teamID]; team != nil {
			snapshot.Teams = append(snapshot.Teams, *team)
		}
	}
	for _, agentID := range agentOrder {
		if agent := agents[agentID]; agent != nil {
			snapshot.Agents = append(snapshot.Agents, *agent)
		}
	}
	snapshot.Counts.Teams = len(snapshot.Teams)
	snapshot.Counts.Agents = len(snapshot.Agents)
	return snapshot
}

// Snapshot replays and reduces matching events from the ledger.
func (l *Ledger) Snapshot(filter Filter) (Snapshot, error) {
	events, err := l.Replay(filter)
	if err != nil {
		return Snapshot{}, err
	}
	return Reduce(events), nil
}

// Snapshot replays and reduces matching events from the default ledger.
func SnapshotFor(filter Filter) (Snapshot, error) { return Default().Snapshot(filter) }

// applyTeamEvent implements the apply team event operation.
func applyTeamEvent(team *TeamSnapshot, event Event) {
	team.WorkspaceRoot = firstNonBlank(event.WorkspaceRoot, team.WorkspaceRoot)
	team.Status = firstNonBlank(event.Status, team.Status)
	team.Message = firstNonBlank(event.Message, team.Message)
	team.LastEventType = strings.TrimSpace(event.Type)
	team.LastEventID = strings.TrimSpace(event.ID)
	team.UpdatedAt = strings.TrimSpace(event.At)
	if len(event.Data) > 0 {
		team.Data = event.Data
		team.Name = firstNonBlank(stringFromAny(event.Data["name"]), team.Name)
		team.TaskCount = intFromAny(event.Data["task_count"], team.TaskCount)
		team.AgentCount = intFromAny(event.Data["agent_count"], team.AgentCount)
		team.TaskIDs = stringsFromAny(event.Data["task_ids"], team.TaskIDs)
		team.AgentIDs = stringsFromAny(event.Data["agent_ids"], team.AgentIDs)
	}
}

// applyAgentEvent implements the apply agent event operation.
func applyAgentEvent(agent *AgentSnapshot, event Event) {
	agent.TeamID = firstNonBlank(event.TeamID, agent.TeamID)
	agent.WorkspaceRoot = firstNonBlank(event.WorkspaceRoot, agent.WorkspaceRoot)
	agent.Status = firstNonBlank(event.Status, agent.Status)
	agent.TaskID = firstNonBlank(event.TaskID, agent.TaskID)
	agent.Message = firstNonBlank(event.Message, agent.Message)
	agent.LastEventType = strings.TrimSpace(event.Type)
	agent.LastEventID = strings.TrimSpace(event.ID)
	agent.UpdatedAt = strings.TrimSpace(event.At)
	if len(event.Data) > 0 {
		agent.Data = event.Data
		agent.Name = firstNonBlank(stringFromAny(event.Data["name"]), agent.Name)
		agent.TaskID = firstNonBlank(stringFromAny(event.Data["task_id"]), agent.TaskID)
	}
}

// firstNonBlank implements the first non blank operation.
func firstNonBlank(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// stringFromAny implements the string from any operation.
func stringFromAny(value any) string {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	default:
		return ""
	}
}

// intFromAny implements the int from any operation.
func intFromAny(value any, fallback int) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case jsonNumberLike:
		if parsed, ok := typed.IntValue(); ok {
			return parsed
		}
	}
	return fallback
}

type jsonNumberLike interface{ IntValue() (int, bool) }

// stringsFromAny implements the strings from any operation.
func stringsFromAny(value any, fallback []string) []string {
	var out []string
	switch typed := value.(type) {
	case []string:
		out = append(out, typed...)
	case []any:
		for _, item := range typed {
			if s := stringFromAny(item); s != "" {
				out = append(out, s)
			}
		}
	}
	if len(out) == 0 {
		return fallback
	}
	sort.Strings(out)
	return out
}

// BuildSnapshot is kept for compatibility with earlier reducer callers.
func BuildSnapshot(events []Event, _ Filter) Snapshot { return Reduce(events) }

// SnapshotForFilter is kept for compatibility with earlier reducer callers.
func SnapshotForFilter(filter Filter) (Snapshot, error) { return SnapshotFor(filter) }
