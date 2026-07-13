// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

func TestLaunchTeamAgentBatchStartsLanesConcurrently(t *testing.T) {
	originalLauncher := launchTeamAgentLaneFunc
	defer func() { launchTeamAgentLaneFunc = originalLauncher }()

	started := make(chan string, 3)
	release := make(chan struct{})
	var running int32
	var maxRunning int32

	launchTeamAgentLaneFunc = func(launch teamAgentLaunch, _ AgentDefaultRoute, teamID, teamWorkspaceRoot string, _ TeamMonitorPublisher) (*tools.AgentOutput, map[string]interface{}, []string, error) {
		current := atomic.AddInt32(&running, 1)
		for {
			observed := atomic.LoadInt32(&maxRunning)
			if current <= observed || atomic.CompareAndSwapInt32(&maxRunning, observed, current) {
				break
			}
		}
		started <- launch.TaskID
		<-release
		atomic.AddInt32(&running, -1)

		agentID := "agent-" + launch.TaskID
		return &tools.AgentOutput{AgentID: agentID, Status: "running"}, map[string]interface{}{
			"agent_id":            agentID,
			"task_id":             launch.TaskID,
			"team_id":             teamID,
			"team_workspace_root": teamWorkspaceRoot,
		}, []string{"warning-" + launch.TaskID}, nil
	}

	launches := []teamAgentLaunch{
		{TaskID: "one", Prompt: "prompt one", Description: "one"},
		{TaskID: "two", Prompt: "prompt two", Description: "two"},
		{TaskID: "three", Prompt: "prompt three", Description: "three"},
	}

	done := make(chan struct{})
	var agentIDs []string
	var agents []map[string]interface{}
	var warnings []string
	go func() {
		defer close(done)
		agentIDs, agents, warnings = launchTeamAgentBatch(launches, AgentDefaultRoute{}, "team-1", "/workspace", nil)
	}()

	seen := map[string]bool{}
	deadline := time.After(2 * time.Second)
	for len(seen) < 2 {
		select {
		case taskID := <-started:
			seen[taskID] = true
		case <-done:
			t.Fatalf("launchTeamAgentBatch returned before blocked launchers were released")
		case <-deadline:
			t.Fatalf("timed out waiting for concurrent lane starts; saw=%v maxRunning=%d", seen, atomic.LoadInt32(&maxRunning))
		}
	}
	if got := atomic.LoadInt32(&maxRunning); got < 2 {
		t.Fatalf("max concurrent launchers = %d, want at least 2", got)
	}

	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for launchTeamAgentBatch to finish")
	}

	wantIDs := []string{"agent-one", "agent-two", "agent-three"}
	if fmt.Sprint(agentIDs) != fmt.Sprint(wantIDs) {
		t.Fatalf("agent IDs order = %v, want %v", agentIDs, wantIDs)
	}
	if len(agents) != len(launches) || len(warnings) != len(launches) {
		t.Fatalf("agents=%d warnings=%d, want %d each", len(agents), len(warnings), len(launches))
	}
	for i, agent := range agents {
		if got, want := agent["task_id"], launches[i].TaskID; got != want {
			t.Fatalf("agents[%d] task_id = %v, want %s", i, got, want)
		}
	}
}
