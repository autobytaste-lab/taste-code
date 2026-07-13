// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Automation path, persistence, team snapshot, and result helpers.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// automationCWD implements the automation cwd operation.
func automationCWD(cwd string) (string, error) {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	return filepath.Abs(cwd)
}

// normalizePlanningDir implements the normalize planning dir operation.
func normalizePlanningDir(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ".planning"
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return strings.Trim(value, string(filepath.Separator))
}

// automationPlanningFile implements the automation planning file operation.
func automationPlanningFile(cwd, planningDir, name string) string {
	if filepath.IsAbs(planningDir) {
		return filepath.Join(planningDir, name)
	}
	return filepath.Join(cwd, planningDir, name)
}

// automationStateDir implements the automation state dir operation.
func automationStateDir(cwd string) string {
	return filepath.Join(cwd, ".tastecode", "automation")
}

// automationStatePath implements the automation state path operation.
func automationStatePath(cwd, runID string) string {
	return filepath.Join(automationStateDir(cwd), runID+".json")
}

// saveAutomationState implements the save automation state operation.
func saveAutomationState(state automationState) error {
	state.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	dir := automationStateDir(state.CWD)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := automationStatePath(state.CWD, state.RunID)
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// loadAutomationState implements the load automation state operation.
func loadAutomationState(cwd, runID string) (automationState, string, error) {
	runID = strings.TrimSpace(runID)
	path := ""
	if runID != "" {
		path = automationStatePath(cwd, runID)
	} else {
		var err error
		path, err = latestAutomationStatePath(cwd)
		if err != nil {
			return automationState{}, "", err
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return automationState{}, "", err
	}
	var state automationState
	if err := json.Unmarshal(data, &state); err != nil {
		return automationState{}, "", err
	}
	return state, path, nil
}

// latestAutomationStatePath implements the latest automation state path operation.
func latestAutomationStatePath(cwd string) (string, error) {
	dir := automationStateDir(cwd)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var latestPath string
	var latestTime time.Time
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if latestPath == "" || info.ModTime().After(latestTime) {
			latestPath = filepath.Join(dir, entry.Name())
			latestTime = info.ModTime()
		}
	}
	if latestPath == "" {
		return "", fmt.Errorf("no automation runs found in %s", dir)
	}
	return latestPath, nil
}

// automationTeamSnapshot implements the automation team snapshot operation.
func automationTeamSnapshot(teamID string) map[string]interface{} {
	teamID = strings.TrimSpace(teamID)
	if teamID == "" {
		return nil
	}
	raw, err := handleTeamGetBuiltin(mustJSON(map[string]interface{}{"team_id": teamID}))
	if err != nil {
		return map[string]interface{}{"team_id": teamID, "status": "unknown", "error": err.Error()}
	}
	var team map[string]interface{}
	if json.Unmarshal([]byte(raw), &team) != nil {
		return map[string]interface{}{"team_id": teamID, "status": "unknown"}
	}
	return team
}

// refreshAutomationStatus implements the refresh automation status operation.
func refreshAutomationStatus(state *automationState, team map[string]interface{}) {
	if state == nil || team == nil {
		return
	}
	if status := stringValue(team["status"]); status != "" {
		state.Status = status
	}
	if teamOrchestrationActive(team) {
		state.Status = TeamRunning.String()
	}
	if state.Status == TeamCompleted.String() && nextAutomationPhase(*state) == nil {
		state.Status = "complete"
	}
}

// automationResultFromState implements the automation result from state operation.
func automationResultFromState(state automationState, action string, team map[string]interface{}) (string, error) {
	path := automationStatePath(state.CWD, state.RunID)
	next := []string{"/automation status " + state.RunID}
	if state.Status == TeamCompleted.String() || state.Status == "phase_completed" {
		next = append(next, "/automation continue "+state.RunID)
	}
	if state.Status == "complete" {
		next = []string{"automation run complete"}
	}
	return toJSON(automationResult{
		Mode:      "automation",
		Action:    action,
		RunID:     state.RunID,
		Status:    state.Status,
		Objective: state.Objective,
		Current:   state.Current,
		TeamID:    state.TeamID,
		Team:      team,
		Profile:   state.Profile,
		WorkerIDs: append([]string(nil), state.WorkerIDs...),
		Workers:   automationWorkerSnapshots(state.WorkerIDs),
		Phases:    state.Phases,
		StatePath: path,
		Warnings:  state.Warnings,
		Next:      next,
	})
}
