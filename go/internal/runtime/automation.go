package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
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
	RunID       string            `json:"run_id"`
	Objective   string            `json:"objective,omitempty"`
	CWD         string            `json:"cwd"`
	PlanningDir string            `json:"planning_dir"`
	Status      string            `json:"status"`
	Current     *automationPhase  `json:"current_phase,omitempty"`
	TeamID      string            `json:"team_id,omitempty"`
	FromPhase   string            `json:"from_phase,omitempty"`
	ToPhase     string            `json:"to_phase,omitempty"`
	OnlyPhase   string            `json:"only_phase,omitempty"`
	Interactive bool              `json:"interactive,omitempty"`
	Phases      []automationPhase `json:"phases"`
	Warnings    []string          `json:"warnings,omitempty"`
	CreatedAt   string            `json:"created_at"`
	UpdatedAt   string            `json:"updated_at"`
}

type automationResult struct {
	Mode      string                 `json:"mode"`
	Action    string                 `json:"action"`
	RunID     string                 `json:"run_id,omitempty"`
	Status    string                 `json:"status"`
	Objective string                 `json:"objective,omitempty"`
	Current   *automationPhase       `json:"current_phase,omitempty"`
	TeamID    string                 `json:"team_id,omitempty"`
	Team      map[string]interface{} `json:"team,omitempty"`
	Phases    []automationPhase      `json:"phases,omitempty"`
	StatePath string                 `json:"state_path,omitempty"`
	Warnings  []string               `json:"warnings,omitempty"`
	Next      []string               `json:"next,omitempty"`
}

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
	team, err := launchAutomationPhase(state, params)
	if err != nil {
		state.Status = "failed"
		state.Warnings = append(state.Warnings, err.Error())
		_ = saveAutomationState(state)
		return "", err
	}
	state.TeamID = stringValue(team["team_id"])
	state.Status = stringValue(team["status"])
	if state.Status == "" {
		state.Status = "running"
	}
	if err := saveAutomationState(state); err != nil {
		return "", err
	}
	return automationResultFromState(state, "start", team)
}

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
	state.TeamID = stringValue(launched["team_id"])
	if status := stringValue(launched["status"]); status != "" {
		state.Status = status
	}
	state.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	if err := saveAutomationState(state); err != nil {
		return "", err
	}
	return automationResultFromState(state, "continue", launched)
}

func launchAutomationPhase(state automationState, params automationInput) (map[string]interface{}, error) {
	if state.Current == nil {
		return nil, fmt.Errorf("automation has no current phase")
	}
	objective := strings.TrimSpace(params.Objective)
	if objective == "" {
		objective = strings.TrimSpace(state.Objective)
	}
	if objective == "" {
		objective = fmt.Sprintf("Complete Phase %s: %s", state.Current.Number, state.Current.Name)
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
		IsolateWorkspace: params.IsolateWorkspace,
		Wait:             params.Wait,
		TimeoutSeconds:   params.TimeoutSeconds,
	}
	raw, err := startAutonomousTeam(payload)
	if err != nil {
		return nil, err
	}
	var result autonomousLaunchResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, fmt.Errorf("decode autonomous output: %w", err)
	}
	if result.Team != nil {
		return result.Team, nil
	}
	return map[string]interface{}{"team_id": result.TeamID, "status": result.Status}, nil
}

func automationPhasePrompt(objective string, state automationState) string {
	current := state.Current
	phaseLabel := "unknown"
	phaseName := "unknown"
	if current != nil {
		phaseLabel = current.Number
		phaseName = current.Name
	}
	mode := "autonomous"
	if state.Interactive {
		mode = "interactive"
	}
	return fmt.Sprintf(`Automation mode phase %s: %s

Overall objective:
%s

Workflow:
- Use a GSD-style discuss -> plan -> execute loop for this phase.
- Discuss only when a real blocker, missing requirement, or explicit user decision is needed.
- Plan scoped work before editing, then execute with focused tool use.
- Coordinate lanes through concrete ownership. Do not undo work from another lane.
- Read %s/ROADMAP.md and %s/STATE.md when present.
- Report changed files, verification commands, blockers, and remaining risks.

Automation run: %s
Mode: %s`, phaseLabel, phaseName, objective, state.PlanningDir, state.PlanningDir, state.RunID, mode)
}

func discoverAutomationPhases(cwd, planningDir, objective string) ([]automationPhase, []string, error) {
	roadmap := automationPlanningFile(cwd, planningDir, "ROADMAP.md")
	content, err := os.ReadFile(roadmap)
	if err != nil {
		if os.IsNotExist(err) {
			created, bootstrapErr := bootstrapAutomationPlanning(cwd, planningDir, objective)
			if bootstrapErr != nil {
				return nil, nil, bootstrapErr
			}
			content, err = os.ReadFile(roadmap)
			if err != nil {
				return nil, nil, err
			}
			phases := parseRoadmapPhases(string(content))
			if len(phases) == 0 {
				return nil, nil, fmt.Errorf("%s has no detectable phases after bootstrap", roadmap)
			}
			return phases, []string{fmt.Sprintf("new-project planning bootstrapped: %s", strings.Join(created, ", "))}, nil
		}
		return nil, nil, err
	}
	phases := parseRoadmapPhases(string(content))
	if len(phases) == 0 {
		return nil, nil, fmt.Errorf("%s has no detectable phases", roadmap)
	}
	return phases, nil, nil
}

func bootstrapAutomationPlanning(cwd, planningDir, objective string) ([]string, error) {
	planningRoot := planningDir
	if !filepath.IsAbs(planningRoot) {
		planningRoot = filepath.Join(cwd, planningDir)
	}
	if err := os.MkdirAll(filepath.Join(planningRoot, "phases"), 0o755); err != nil {
		return nil, err
	}
	projectName := automationProjectName(cwd)
	objective = strings.TrimSpace(objective)
	if objective == "" {
		objective = fmt.Sprintf("Build %s into a production-ready project", projectName)
	}
	signals := automationProjectSignals(cwd)
	now := time.Now().UTC().Format(time.RFC3339)
	files := map[string]string{
		"PROJECT.md":      automationProjectDocument(projectName, objective, cwd, signals, now),
		"REQUIREMENTS.md": automationRequirementsDocument(projectName, objective, now),
		"ROADMAP.md":      automationRoadmapDocument(projectName, objective, now),
		"STATE.md":        automationStateDocument(projectName, now),
	}
	created := make([]string, 0, len(files))
	for name, content := range files {
		path := filepath.Join(planningRoot, name)
		if _, err := os.Stat(path); err == nil {
			continue
		} else if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return nil, err
		}
		created = append(created, filepath.Join(planningDir, name))
	}
	sort.Strings(created)
	return created, nil
}

func automationProjectName(cwd string) string {
	base := strings.TrimSpace(filepath.Base(cwd))
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "new project"
	}
	return base
}

func automationProjectSignals(cwd string) []string {
	entries, err := os.ReadDir(cwd)
	if err != nil {
		return nil
	}
	signals := []string{}
	interesting := map[string]bool{
		"go.mod": true, "package.json": true, "Cargo.toml": true, "pyproject.toml": true,
		"requirements.txt": true, "README.md": true, "Makefile": true, "Dockerfile": true,
		"composer.json": true, "Gemfile": true, "pom.xml": true, "build.gradle": true,
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") && name != ".gitignore" {
			continue
		}
		if interesting[name] || strings.HasSuffix(name, ".sln") || strings.HasSuffix(name, ".csproj") {
			signals = append(signals, name)
		}
	}
	sort.Strings(signals)
	if len(signals) > 12 {
		return signals[:12]
	}
	return signals
}

func automationProjectDocument(projectName, objective, cwd string, signals []string, now string) string {
	if len(signals) == 0 {
		signals = []string{"No framework files detected yet"}
	}
	return fmt.Sprintf(`# %s Project Context

Generated: %s
Workspace: %s

## Objective

%s

## Detected Starting Point

%s

## Operating Rules

- Use automation-first execution: the assistant performs file, shell, test, and verification work directly.
- Ask the user only for product decisions, credentials, external access, or irreversible choices.
- Keep all planning state in this .planning directory.
`, projectName, now, cwd, objective, "- "+strings.Join(signals, "\n- "))
}

func automationRequirementsDocument(projectName, objective, now string) string {
	return fmt.Sprintf(`# %s Requirements

Generated: %s

## Goal

%s

## Version 1 Requirements

| ID | Requirement | Priority | Status |
| --- | --- | --- | --- |
| CORE-01 | Establish a working project baseline with documented architecture and runnable local commands. | P0 | Todo |
| CORE-02 | Implement the core user-facing or developer-facing workflow described by the project objective. | P0 | Todo |
| CORE-03 | Add configuration, persistence, integration, and error handling needed for production use. | P1 | Todo |
| CORE-04 | Add focused tests, verification commands, and release documentation. | P1 | Todo |
`, projectName, now, objective)
}

func automationRoadmapDocument(projectName, objective, now string) string {
	return fmt.Sprintf(`# Project Roadmap

Generated: %s

Project: %s

Objective: %s

| Phase | Name | Status | Success Criteria |
| --- | --- | --- | --- |
| 1 | Project baseline and architecture | Todo | Local commands are known; architecture and constraints are documented; first runnable skeleton exists. |
| 2 | Core workflow implementation | Todo | Main workflow works end to end; key user/developer path is implemented; failures are surfaced clearly. |
| 3 | Production integration hardening | Todo | Configuration, persistence, integrations, and recovery paths behave predictably. |
| 4 | Verification and release readiness | Todo | Tests pass; docs explain usage; remaining risks and follow-ups are recorded. |

## Phase 1: Project baseline and architecture

- Map the current workspace and decide the implementation stack.
- Create or update the runnable project skeleton.
- Document local build/test/run commands.

## Phase 2: Core workflow implementation

- Build the primary workflow required by the project objective.
- Keep behavior observable through CLI, UI, API, or tests as appropriate.
- Capture changed files and implementation decisions.

## Phase 3: Production integration hardening

- Add configuration, persistence, external integration, and recovery behavior.
- Harden validation, errors, logging, and operational boundaries.
- Remove placeholder behavior from the main path.

## Phase 4: Verification and release readiness

- Add or update tests covering the completed workflow.
- Run verification commands and document results.
- Update README or usage docs and summarize residual risks.
`, now, projectName, objective)
}

func automationStateDocument(projectName, now string) string {
	return fmt.Sprintf(`# %s State

Status: Ready
Current Phase: none
Current Phase Name: none
Last Activity: %s -- New-project planning bootstrapped.

## Notes

- Use /automation to start or continue autonomous execution.
- Use /automation status to inspect the current run.
`, projectName, now)
}

func parseRoadmapPhases(content string) []automationPhase {
	headingRe := regexp.MustCompile(`(?i)^#{2,6}\s*(?:phase\s*)?([0-9]+(?:\.[0-9]+)*)[\).:\-\s]+(.+?)\s*$`)
	phaseWordRe := regexp.MustCompile(`(?i)^#{1,6}\s*phase\s+([0-9]+(?:\.[0-9]+)*)\s*(?:[:\-]\s*)?(.+?)\s*$`)
	seen := map[string]automationPhase{}
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|") {
			if phase, ok := parseRoadmapTableRow(trimmed); ok {
				seen[phase.Number] = phase
			}
			continue
		}
		if match := phaseWordRe.FindStringSubmatch(trimmed); match != nil {
			seen[match[1]] = automationPhase{Number: match[1], Name: cleanupPhaseName(match[2]), Complete: isAutomationComplete(match[2])}
			continue
		}
		if match := headingRe.FindStringSubmatch(trimmed); match != nil {
			seen[match[1]] = automationPhase{Number: match[1], Name: cleanupPhaseName(match[2]), Complete: isAutomationComplete(match[2])}
		}
	}
	phases := make([]automationPhase, 0, len(seen))
	for _, phase := range seen {
		if phase.Name == "" {
			phase.Name = "Phase " + phase.Number
		}
		phases = append(phases, phase)
	}
	sort.Slice(phases, func(i, j int) bool {
		return automationPhaseLess(phases[i].Number, phases[j].Number)
	})
	return phases
}

func parseRoadmapTableRow(row string) (automationPhase, bool) {
	cells := strings.Split(strings.Trim(row, "|"), "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	if len(cells) < 2 {
		return automationPhase{}, false
	}
	if strings.Contains(strings.ToLower(strings.Join(cells, " ")), "---") {
		return automationPhase{}, false
	}
	number := strings.TrimPrefix(strings.ToLower(cells[0]), "phase ")
	if _, err := strconv.ParseFloat(number, 64); err != nil {
		if len(cells) > 2 {
			number = strings.TrimPrefix(strings.ToLower(cells[1]), "phase ")
		}
		if _, err := strconv.ParseFloat(number, 64); err != nil {
			return automationPhase{}, false
		}
		return automationPhase{Number: number, Name: cleanupPhaseName(cells[2]), Status: tableStatus(cells[3:]), Complete: isAutomationComplete(strings.Join(cells[3:], " "))}, true
	}
	status := tableStatus(cells[2:])
	return automationPhase{Number: number, Name: cleanupPhaseName(cells[1]), Status: status, Complete: isAutomationComplete(status)}, true
}

func tableStatus(cells []string) string {
	for _, cell := range cells {
		lower := strings.ToLower(cell)
		if strings.Contains(lower, "complete") || strings.Contains(lower, "done") || strings.Contains(lower, "progress") || strings.Contains(lower, "todo") || strings.Contains(lower, "not started") || strings.Contains(cell, "✅") || strings.Contains(cell, "[x]") {
			return cell
		}
	}
	if len(cells) == 0 {
		return ""
	}
	return strings.TrimSpace(strings.Join(cells, " | "))
}

func cleanupPhaseName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.Trim(name, "`")
	name = strings.TrimSpace(strings.TrimPrefix(name, "-"))
	for _, marker := range []string{"✅", "[x]", "[X]"} {
		name = strings.TrimSpace(strings.ReplaceAll(name, marker, ""))
	}
	return name
}

func isAutomationComplete(value string) bool {
	lower := strings.ToLower(value)
	return strings.Contains(value, "✅") || strings.Contains(lower, "[x]") || strings.Contains(lower, "complete") || strings.Contains(lower, "done")
}

func filterAutomationPhases(phases []automationPhase, from, to, only string) []automationPhase {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	only = strings.TrimSpace(only)
	filtered := make([]automationPhase, 0, len(phases))
	for _, phase := range phases {
		if phase.Complete {
			continue
		}
		if only != "" && !phaseNumberEqual(phase.Number, only) {
			continue
		}
		if from != "" && automationPhaseLess(phase.Number, from) {
			continue
		}
		if to != "" && automationPhaseLess(to, phase.Number) {
			continue
		}
		filtered = append(filtered, phase)
	}
	return filtered
}

func nextAutomationPhase(state automationState) *automationPhase {
	if state.Current == nil {
		return nil
	}
	for i, phase := range state.Phases {
		if phaseNumberEqual(phase.Number, state.Current.Number) && i+1 < len(state.Phases) {
			next := state.Phases[i+1]
			return &next
		}
	}
	return nil
}

func automationPhaseLess(left, right string) bool {
	leftNum, leftErr := strconv.ParseFloat(strings.TrimSpace(left), 64)
	rightNum, rightErr := strconv.ParseFloat(strings.TrimSpace(right), 64)
	if leftErr == nil && rightErr == nil {
		return leftNum < rightNum
	}
	return strings.TrimSpace(left) < strings.TrimSpace(right)
}

func phaseNumberEqual(left, right string) bool {
	return strings.EqualFold(strings.TrimSpace(left), strings.TrimSpace(right))
}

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

func automationPlanningFile(cwd, planningDir, name string) string {
	if filepath.IsAbs(planningDir) {
		return filepath.Join(planningDir, name)
	}
	return filepath.Join(cwd, planningDir, name)
}

func automationStateDir(cwd string) string {
	return filepath.Join(cwd, ".tastecode", "automation")
}

func automationStatePath(cwd, runID string) string {
	return filepath.Join(automationStateDir(cwd), runID+".json")
}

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

func refreshAutomationStatus(state *automationState, team map[string]interface{}) {
	if state == nil || team == nil {
		return
	}
	if status := stringValue(team["status"]); status != "" {
		state.Status = status
	}
	if state.Status == TeamCompleted.String() && nextAutomationPhase(*state) == nil {
		state.Status = "complete"
	}
}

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
		Phases:    state.Phases,
		StatePath: path,
		Warnings:  state.Warnings,
		Next:      next,
	})
}
