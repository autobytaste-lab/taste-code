package runtime

import "time"

const (
	TeamMonitorEventTeamCreated        = "team.created"
	TeamMonitorEventTeamStarted        = "team.started"
	TeamMonitorEventTeamStatusChanged  = "team.status_changed"
	TeamMonitorEventTeamCompleted      = "team.completed"
	TeamMonitorEventTeamFailed         = "team.failed"
	TeamMonitorEventTeamCancelled      = "team.cancelled"
	TeamMonitorEventTeamSummaryUpdated = "team.summary_updated"

	TeamMonitorEventAgentCreated         = "agent.created"
	TeamMonitorEventAgentStarted         = "agent.started"
	TeamMonitorEventAgentStatusChanged   = "agent.status_changed"
	TeamMonitorEventAgentActivityChanged = "agent.activity_changed"
	TeamMonitorEventAgentToolStarted     = "agent.tool_started"
	TeamMonitorEventAgentToolFinished    = "agent.tool_finished"
	TeamMonitorEventAgentMessage         = "agent.message"
	TeamMonitorEventAgentCompleted       = "agent.completed"
	TeamMonitorEventAgentFailed          = "agent.failed"
	TeamMonitorEventAgentRetrying        = "agent.retrying"

	TeamMonitorEventSnapshotRequired = "monitor.snapshot_required"
	TeamMonitorEventHeartbeat        = "monitor.heartbeat"
	TeamMonitorEventError            = "monitor.error"
)

type TeamMonitorEvent struct {
	ID        string         `json:"id"`
	Sequence  int64          `json:"sequence"`
	Type      string         `json:"type"`
	TeamID    string         `json:"team_id,omitempty"`
	AgentID   string         `json:"agent_id,omitempty"`
	LaneID    string         `json:"lane_id,omitempty"`
	Timestamp time.Time      `json:"timestamp"`
	Payload   map[string]any `json:"payload,omitempty"`
}

type TeamMonitorFilter struct {
	TeamID  string
	AgentID string
	LaneID  string
}

type TeamMonitorPublisher interface {
	Publish(TeamMonitorEvent) TeamMonitorEvent
}

func (f TeamMonitorFilter) Matches(event TeamMonitorEvent) bool {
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
