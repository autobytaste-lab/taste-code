// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Automation request/state types and run lifecycle handlers.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type automationInput struct {
	Action           string `json:"action,omitempty"`
	Objective        string `json:"objective,omitempty"`
	RunID            string `json:"run_id,omitempty"`
	CWD              string `json:"cwd,omitempty"`
	PlanningDir      string `json:"planning_dir,omitempty"`
	FromPhase        string `json:"from_phase,omitempty"`
	ToPhase          string `json:"to_phase,omitempty"`
	OnlyPhase        string `json:"only_phase,omitempty"`
	Interactive      bool   `json:"interactive,omitempty"`
	Model            string `json:"model,omitempty"`
	Provider         string `json:"provider,omitempty"`
	BaseURL          string `json:"base_url,omitempty"`
	BaseURLCamel     string `json:"baseURL,omitempty"`
	Privacy          string `json:"privacy,omitempty"`
	LaneCount        int    `json:"lane_count,omitempty"`
	IsolateWorkspace *bool  `json:"isolate_workspace,omitempty"`
	Wait             bool   `json:"wait,omitempty"`
	TimeoutSeconds   int    `json:"timeout_seconds,omitempty"`
}

type automationPhase struct {
	Number   string `json:"number"`
	Name     string `json:"name"`
	Status   string `json:"status,omitempty"`
	Complete bool   `json:"complete"`
}

type automationState struct {
	RunID       string                 `json:"run_id"`
	Objective   string                 `json:"objective,omitempty"`
	CWD         string                 `json:"cwd"`
	PlanningDir string                 `json:"planning_dir"`
	Status      string                 `json:"status"`
	Current     *automationPhase       `json:"current_phase,omitempty"`
	TeamID      string                 `json:"team_id,omitempty"`
	FromPhase   string                 `json:"from_phase,omitempty"`
	ToPhase     string                 `json:"to_phase,omitempty"`
	OnlyPhase   string                 `json:"only_phase,omitempty"`
	Interactive bool                   `json:"interactive,omitempty"`
	Phases      []automationPhase      `json:"phases"`
	Profile     *automationTaskProfile `json:"profile,omitempty"`
	WorkerIDs   []string               `json:"worker_ids,omitempty"`
	Warnings    []string               `json:"warnings,omitempty"`
	CreatedAt   string                 `json:"created_at"`
	UpdatedAt   string                 `json:"updated_at"`
}

type automationTaskProfile struct {
	Kind        string                  `json:"kind"`
	Complexity  string                  `json:"complexity"`
	LaneCount   int                     `json:"lane_count"`
	WorkerCount int                     `json:"worker_count"`
	Reasons     []string                `json:"reasons,omitempty"`
	Graph       *automationGraphProfile `json:"graph,omitempty"`
}

type automationGraphProfile struct {
	Exists    bool   `json:"exists"`
	Stale     bool   `json:"stale"`
	NodeCount int    `json:"node_count"`
	EdgeCount int    `json:"edge_count"`
	BuiltAt   string `json:"built_at,omitempty"`
}

type automationPhaseLaunch struct {
	Team      map[string]interface{}
	Profile   automationTaskProfile
	WorkerIDs []string
}

type automationResult struct {
	Mode      string                   `json:"mode"`
	Action    string                   `json:"action"`
	RunID     string                   `json:"run_id,omitempty"`
	Status    string                   `json:"status"`
	Objective string                   `json:"objective,omitempty"`
	Current   *automationPhase         `json:"current_phase,omitempty"`
	TeamID    string                   `json:"team_id,omitempty"`
	Team      map[string]interface{}   `json:"team,omitempty"`
	Profile   *automationTaskProfile   `json:"profile,omitempty"`
	WorkerIDs []string                 `json:"worker_ids,omitempty"`
	Workers   []map[string]interface{} `json:"workers,omitempty"`
	Phases    []automationPhase        `json:"phases,omitempty"`
	StatePath string                   `json:"state_path,omitempty"`
	Warnings  []string                 `json:"warnings,omitempty"`
	Next      []string                 `json:"next,omitempty"`
}

// handleAutomationBuiltin implements the handle automation builtin operation.
func handleAutomationBuiltin(input string) (string, error) {
	var params automationInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Objective = strings.TrimSpace(input)
	}
	params.Action = strings.ToLower(strings.TrimSpace(params.Action))
	if params.Action == "" {
		params.Action = "start"
	}
	switch params.Action {
	case "start", "run":
		return startAutomationRun(params)
	case "status", "get", "show":
		return automationStatus(params)
	case "continue", "next", "resume":
		return continueAutomationRun(params)
	default:
		return "", fmt.Errorf("unknown automation action %q", params.Action)
	}
}

// startAutomationRun implements the start automation run operation.
func startAutomationRun(params automationInput) (string, error) {
	cwd, err := automationCWD(params.CWD)
	if err != nil {
		return "", err
	}
	params.CWD = cwd
	params.PlanningDir = normalizePlanningDir(params.PlanningDir)
	phases, warnings, err := discoverAutomationPhases(cwd, params.PlanningDir, params.Objective)
	if err != nil {
		return "", err
	}
	phases = filterAutomationPhases(phases, params.FromPhase, params.ToPhase, params.OnlyPhase)
	if len(phases) == 0 {
		return toJSON(automationResult{
			Mode:      "automation",
			Action:    "start",
			Status:    "complete",
			Objective: params.Objective,
			Warnings:  append(warnings, "no incomplete roadmap phases matched the requested filter"),
		})
	}
	runID := strings.TrimSpace(params.RunID)
	if runID == "" {
		runID = fmt.Sprintf("automation-%d", time.Now().UnixMilli())
	}
	now := time.Now().UTC().Format(time.RFC3339)
	state := automationState{
		RunID:       runID,
		Objective:   strings.TrimSpace(params.Objective),
		CWD:         cwd,
		PlanningDir: params.PlanningDir,
		Status:      "running",
		Current:     &phases[0],
		FromPhase:   strings.TrimSpace(params.FromPhase),
		ToPhase:     strings.TrimSpace(params.ToPhase),
		OnlyPhase:   strings.TrimSpace(params.OnlyPhase),
		Interactive: params.Interactive,
		Phases:      phases,
		Warnings:    warnings,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	launched, err := launchAutomationPhase(state, params)
	if err != nil {
		state.Status = "failed"
		state.Warnings = append(state.Warnings, err.Error())
		_ = saveAutomationState(state)
		return "", err
	}
	state.TeamID = stringValue(launched.Team["team_id"])
	state.Status = stringValue(launched.Team["status"])
	if state.Status == "" {
		state.Status = "running"
	}
	state.Profile = &launched.Profile
	state.WorkerIDs = append([]string(nil), launched.WorkerIDs...)
	if err := saveAutomationState(state); err != nil {
		return "", err
	}
	return automationResultFromState(state, "start", launched.Team)
}

// automationStatus implements the automation status operation.
func automationStatus(params automationInput) (string, error) {
	cwd, err := automationCWD(params.CWD)
	if err != nil {
		return "", err
	}
	state, path, err := loadAutomationState(cwd, params.RunID)
	if err != nil {
		return "", err
	}
	team := automationTeamSnapshot(state.TeamID)
	refreshAutomationStatus(&state, team)
	if err := saveAutomationState(state); err != nil {
		return "", err
	}
	resultRaw, err := automationResultFromState(state, "status", team)
	if err != nil {
		return "", err
	}
	var result automationResult
	if json.Unmarshal([]byte(resultRaw), &result) == nil {
		result.StatePath = path
		return toJSON(result)
	}
	return resultRaw, nil
}

// continueAutomationRun implements the continue automation run operation.
func continueAutomationRun(params automationInput) (string, error) {
	cwd, err := automationCWD(params.CWD)
	if err != nil {
		return "", err
	}
	state, _, err := loadAutomationState(cwd, params.RunID)
	if err != nil {
		return "", err
	}
	team := automationTeamSnapshot(state.TeamID)
	refreshAutomationStatus(&state, team)
	if state.Status != TeamCompleted.String() && state.Status != "phase_completed" && state.Status != "complete" {
		if err := saveAutomationState(state); err != nil {
			return "", err
		}
		return automationResultFromState(state, "continue", team)
	}
	next := nextAutomationPhase(state)
	if next == nil {
		state.Status = "complete"
		state.Current = nil
		state.TeamID = ""
		state.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		if err := saveAutomationState(state); err != nil {
			return "", err
		}
		return automationResultFromState(state, "continue", nil)
	}
	state.Current = next
	state.Status = "running"
	params.CWD = state.CWD
	params.PlanningDir = state.PlanningDir
	params.Objective = state.Objective
	params.Interactive = state.Interactive
	launched, err := launchAutomationPhase(state, params)
	if err != nil {
		state.Status = "failed"
		state.Warnings = append(state.Warnings, err.Error())
		_ = saveAutomationState(state)
		return "", err
	}
	state.TeamID = stringValue(launched.Team["team_id"])
	if status := stringValue(launched.Team["status"]); status != "" {
		state.Status = status
	}
	state.Profile = &launched.Profile
	state.WorkerIDs = append([]string(nil), launched.WorkerIDs...)
	state.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := saveAutomationState(state); err != nil {
		return "", err
	}
	return automationResultFromState(state, "continue", launched.Team)
}

// launchAutomationPhase implements the launch automation phase operation.
func launchAutomationPhase(state automationState, params automationInput) (automationPhaseLaunch, error) {
	if state.Current == nil {
		return automationPhaseLaunch{}, fmt.Errorf("automation has no current phase")
	}
	objective := strings.TrimSpace(params.Objective)
	if objective == "" {
		objective = strings.TrimSpace(state.Objective)
	}
	if objective == "" {
		objective = fmt.Sprintf("Complete Phase %s: %s", state.Current.Number, state.Current.Name)
	}
	profile := profileAutomationPhase(objective, state, params)
	profile.Graph = automationGraphProfileForCWD(state.CWD)
	workerIDs, err := createAutomationWorkers(state, profile)
	if err != nil {
		return automationPhaseLaunch{}, err
	}
	payload := autonomousInput{
		Action:           "start",
		Objective:        automationPhasePrompt(objective, state),
		CWD:              state.CWD,
		Model:            params.Model,
		Provider:         params.Provider,
		BaseURL:          params.BaseURL,
		BaseURLCamel:     params.BaseURLCamel,
		LaneCount:        params.LaneCount,
		Lanes:            automationProfileLanes(objective, state, profile, params),
		IsolateWorkspace: params.IsolateWorkspace,
		Wait:             params.Wait,
		TimeoutSeconds:   params.TimeoutSeconds,
	}
	raw, err := startAutonomousTeam(context.Background(), payload)
	if err != nil {
		return automationPhaseLaunch{}, err
	}
	var result autonomousLaunchResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return automationPhaseLaunch{}, fmt.Errorf("decode autonomous output: %w", err)
	}
	launch := automationPhaseLaunch{Profile: profile, WorkerIDs: workerIDs}
	if result.Team != nil {
		launch.Team = result.Team
		return launch, nil
	}
	launch.Team = map[string]interface{}{"team_id": result.TeamID, "status": result.Status}
	return launch, nil
}
