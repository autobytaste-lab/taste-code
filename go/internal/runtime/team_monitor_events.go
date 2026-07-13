// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import "github.com/autobytaste-lab/tastecode-go/internal/teammonitor"

const (
	TeamMonitorEventTeamCreated        = teammonitor.EventTeamCreated
	TeamMonitorEventTeamStarted        = teammonitor.EventTeamStarted
	TeamMonitorEventTeamStatusChanged  = teammonitor.EventTeamStatusChanged
	TeamMonitorEventTeamCompleted      = teammonitor.EventTeamCompleted
	TeamMonitorEventTeamFailed         = teammonitor.EventTeamFailed
	TeamMonitorEventTeamCancelled      = teammonitor.EventTeamCancelled
	TeamMonitorEventTeamSummaryUpdated = teammonitor.EventTeamSummaryUpdated

	TeamMonitorEventAgentCreated         = teammonitor.EventAgentCreated
	TeamMonitorEventAgentStarted         = teammonitor.EventAgentStarted
	TeamMonitorEventAgentStatusChanged   = teammonitor.EventAgentStatusChanged
	TeamMonitorEventAgentActivityChanged = teammonitor.EventAgentActivityChanged
	TeamMonitorEventAgentToolStarted     = teammonitor.EventAgentToolStarted
	TeamMonitorEventAgentToolFinished    = teammonitor.EventAgentToolFinished
	TeamMonitorEventAgentMessage         = teammonitor.EventAgentMessage
	TeamMonitorEventAgentCompleted       = teammonitor.EventAgentCompleted
	TeamMonitorEventAgentFailed          = teammonitor.EventAgentFailed
	TeamMonitorEventAgentRetrying        = teammonitor.EventAgentRetrying

	TeamMonitorEventSnapshotRequired = teammonitor.EventSnapshotRequired
	TeamMonitorEventHeartbeat        = teammonitor.EventHeartbeat
	TeamMonitorEventError            = teammonitor.EventError
)

type TeamMonitorEvent = teammonitor.Event
type TeamMonitorFilter = teammonitor.Filter
type TeamMonitorPublisher = teammonitor.Publisher
