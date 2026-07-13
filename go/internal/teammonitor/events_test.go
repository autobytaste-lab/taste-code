// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package teammonitor

import "testing"

func TestFilterMatchesSpecifiedTargets(t *testing.T) {
	event := Event{TeamID: "team-a", AgentID: "agent-a", LaneID: "lane-a"}
	tests := []struct {
		name   string
		filter Filter
		want   bool
	}{
		{name: "all", filter: Filter{}, want: true},
		{name: "team", filter: Filter{TeamID: "team-a"}, want: true},
		{name: "agent mismatch", filter: Filter{AgentID: "agent-b"}, want: false},
		{name: "lane", filter: Filter{TeamID: "team-a", LaneID: "lane-a"}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.filter.Matches(event); got != tt.want {
				t.Fatalf("Matches() = %v, want %v", got, tt.want)
			}
		})
	}
}
