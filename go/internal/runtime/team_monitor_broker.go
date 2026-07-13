// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import "github.com/autobytaste-lab/tastecode-go/internal/teammonitor"

// TeamMonitorBroker remains as a compatibility alias while callers migrate to
// the transport-neutral teammonitor package.
type TeamMonitorBroker = teammonitor.Broker

func NewTeamMonitorBroker(bufferSize int) *TeamMonitorBroker {
	return teammonitor.NewBroker(bufferSize)
}
