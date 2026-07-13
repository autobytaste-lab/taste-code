// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package teammonitor owns the transport-neutral event contract used to
// observe multi-agent team activity.
package teammonitor

import "time"

const (
	EventTeamCreated        = "team.created"
	EventTeamStarted        = "team.started"
	EventTeamStatusChanged  = "team.status_changed"
	EventTeamCompleted      = "team.completed"
	EventTeamFailed         = "team.failed"
	EventTeamCancelled      = "team.cancelled"
	EventTeamSummaryUpdated = "team.summary_updated"

	EventAgentCreated         = "agent.created"
	EventAgentStarted         = "agent.started"
	EventAgentStatusChanged   = "agent.status_changed"
	EventAgentActivityChanged = "agent.activity_changed"
	EventAgentToolStarted     = "agent.tool_started"
	EventAgentToolFinished    = "agent.tool_finished"
	EventAgentMessage         = "agent.message"
	EventAgentCompleted       = "agent.completed"
	EventAgentFailed          = "agent.failed"
	EventAgentRetrying        = "agent.retrying"

	EventSnapshotRequired = "monitor.snapshot_required"
	EventHeartbeat        = "monitor.heartbeat"
	EventError            = "monitor.error"
)

// Event is a single team or agent lifecycle update.
type Event struct {
	ID        string         `json:"id"`
	Sequence  int64          `json:"sequence"`
	Type      string         `json:"type"`
	TeamID    string         `json:"team_id,omitempty"`
	AgentID   string         `json:"agent_id,omitempty"`
	LaneID    string         `json:"lane_id,omitempty"`
	Timestamp time.Time      `json:"timestamp"`
	Payload   map[string]any `json:"payload,omitempty"`
}

// Filter selects events for one team, agent, or lane. Empty fields match all.
type Filter struct {
	TeamID  string
	AgentID string
	LaneID  string
}

// Publisher is the outbound event port used by workforce orchestration.
type Publisher interface {
	Publish(Event) Event
}

// Matches reports whether an event is included by the filter.
func (f Filter) Matches(event Event) bool {
	if f.TeamID != "" && event.TeamID != f.TeamID {
		return false
	}
	if f.AgentID != "" && event.AgentID != f.AgentID {
		return false
	}
	if f.LaneID != "" && event.LaneID != f.LaneID {
		return false
	}
	return true
}
