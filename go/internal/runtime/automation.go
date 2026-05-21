package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/knowledgegraph"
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

// profileAutomationPhase implements the profile automation phase operation.
func profileAutomationPhase(objective string, state automationState, params automationInput) automationTaskProfile {
	text := strings.ToLower(strings.Join([]string{
		objective,
		state.Objective,
		automationPhaseText(state.Current),
	}, " "))
	kind := automationTaskKind(text)
	score, reasons := automationComplexityScore(text, state)
	complexity := "simple"
	switch {
	case score >= 8:
		complexity = "very_high"
	case score >= 5:
		complexity = "high"
	case score >= 3:
		complexity = "medium"
	}
	laneCount := 2
	switch complexity {
	case "medium":
		laneCount = 3
	case "high":
		laneCount = 4
	case "very_high":
		laneCount = 5
	}
	if kind == "verification_release" && laneCount < 3 {
		laneCount = 3
	}
	if kind == "architecture_discovery" && laneCount < 3 {
		laneCount = 3
	}
	maxLanes := DetectParallelism().AgentLaneParallelism
	if maxLanes < 3 {
		maxLanes = 3
	}
	if laneCount > maxLanes {
		laneCount = maxLanes
	}
	if params.LaneCount > 0 {
		laneCount = params.LaneCount
		if laneCount > maxLanes {
			laneCount = maxLanes
		}
		if laneCount < 1 {
			laneCount = 1
		}
		reasons = append(reasons, "lane_count overridden by automation input")
	}
	workerCount := 0
	if complexity == "high" || complexity == "very_high" {
		workerCount = 1
	}
	if complexity == "very_high" && laneCount >= 5 {
		workerCount = 2
	}
	return automationTaskProfile{
		Kind:        kind,
		Complexity:  complexity,
		LaneCount:   laneCount,
		WorkerCount: workerCount,
		Reasons:     reasons,
	}
}

// automationTaskKind implements the automation task kind operation.
func automationTaskKind(text string) string {
	switch {
	case containsAny(text, "security", "auth", "permission", "vulnerability", "secrets", "oauth"):
		return "security"
	case containsAny(text, "ui", "ux", "frontend", "screen", "tui", "layout", "design"):
		return "ui"
	case containsAny(text, "performance", "perf", "latency", "parallel", "concurrent", "scale", "memory"):
		return "performance"
	case containsAny(text, "test", "verify", "verification", "qa", "review", "release", "readiness"):
		return "verification_release"
	case containsAny(text, "integration", "provider", "api", "database", "persistence", "config", "mcp", "plugin"):
		return "integration_hardening"
	case containsAny(text, "architecture", "baseline", "stack", "design system", "discovery", "research", "roadmap"):
		return "architecture_discovery"
	case containsAny(text, "docs", "documentation", "readme", "guide", "tutorial"):
		return "documentation"
	default:
		return "implementation"
	}
}

// automationComplexityScore implements the automation complexity score operation.
func automationComplexityScore(text string, state automationState) (int, []string) {
	score := 1
	reasons := []string{"default phase execution requires at least a small team"}
	if len(text) > 900 {
		score += 2
		reasons = append(reasons, "long objective/phase context")
	} else if len(text) > 450 {
		score++
		reasons = append(reasons, "moderate objective/phase context")
	}
	if containsAny(text, "multi", "multiple", "end to end", "e2e", "cross", "migration", "production", "hardening") {
		score += 2
		reasons = append(reasons, "cross-cutting or production-hardening language")
	}
	if containsAny(text, "security", "auth", "oauth", "database", "persistence", "mcp", "provider", "streaming", "concurrent", "parallel") {
		score += 2
		reasons = append(reasons, "integration/security/concurrency risk")
	}
	if countContainsAny(text, "provider", "streaming", "persistence", "config", "recovery", "database", "oauth", "mcp", "plugin") >= 3 {
		score += 2
		reasons = append(reasons, "multiple integration surfaces")
	}
	if containsAny(text, "ui", "ux", "frontend", "tui", "docs", "test", "qa", "review") {
		score++
		reasons = append(reasons, "requires specialized validation or presentation work")
	}
	if state.Current != nil {
		switch strings.TrimSpace(state.Current.Number) {
		case "3", "4":
			score++
			reasons = append(reasons, "later roadmap phase needs hardening or release verification")
		}
	}
	if len(state.Phases) >= 4 {
		score++
		reasons = append(reasons, "roadmap has multiple phases")
	}
	return score, reasons
}

// automationProfileLanes implements the automation profile lanes operation.
func automationProfileLanes(objective string, state automationState, profile automationTaskProfile, params automationInput) []autonomousLaneIn {
	baseObjective := automationPhasePrompt(objective, state)
	templates := automationLaneTemplates(profile.Kind)
	if profile.LaneCount < len(templates) {
		templates = templates[:profile.LaneCount]
	}
	for len(templates) < profile.LaneCount {
		templates = append(templates, autonomousLaneIn{
			Name:           fmt.Sprintf("implement-%d", len(templates)+1),
			Description:    "Implement a scoped slice of the phase and coordinate with the other lanes.",
			SubagentType:   "general-purpose",
			Responsibility: "implement",
		})
	}
	lanes := make([]autonomousLaneIn, 0, len(templates))
	for _, lane := range templates {
		if lane.Responsibility == "" {
			lane.Responsibility = autonomousLaneResponsibility(lane)
		}
		lane.Complexity = profile.Complexity
		if lane.Privacy == "" {
			lane.Privacy = strings.TrimSpace(params.Privacy)
		}
		lane.Prompt = automationLanePrompt(baseObjective, state, profile, lane)
		if lane.Model == "" {
			lane.Model = params.Model
		}
		if lane.Provider == "" {
			lane.Provider = params.Provider
		}
		if lane.BaseURL == "" {
			lane.BaseURL = firstNonEmpty(params.BaseURL, params.BaseURLCamel)
		}
		lanes = append(lanes, lane)
	}
	return lanes
}

// automationLaneTemplates implements the automation lane templates operation.
func automationLaneTemplates(kind string) []autonomousLaneIn {
	switch kind {
	case "architecture_discovery":
		return []autonomousLaneIn{
			{Name: "researcher", Description: "Research requirements, existing code, constraints, and unknowns before design decisions.", SubagentType: "Explore", Responsibility: "research"},
			{Name: "system-engineer", Description: "Design the system shape, integration boundaries, and operational constraints.", SubagentType: "Plan", Responsibility: "architecture"},
			{Name: "architect", Description: "Select implementation approach, interfaces, data flow, and technology stack tradeoffs.", SubagentType: "Plan", Responsibility: "architecture"},
			{Name: "implementer", Description: "Apply the chosen baseline or architecture changes in scoped files.", SubagentType: "general-purpose", Responsibility: "implement"},
			{Name: "reviewer", Description: "Review architecture decisions, risks, and missing verification.", SubagentType: "Verification", Responsibility: "review"},
		}
	case "verification_release":
		return []autonomousLaneIn{
			{Name: "qa", Description: "Run and expand focused verification for the completed workflow.", SubagentType: "Verification", Responsibility: "qa"},
			{Name: "reviewer", Description: "Review changes for regressions, missing tests, and release blockers.", SubagentType: "Verification", Responsibility: "review"},
			{Name: "docs", Description: "Update usage notes, release notes, and residual risk documentation.", SubagentType: "general-purpose", Responsibility: "docs"},
			{Name: "fixer", Description: "Fix issues found by QA and reviewer lanes without broad refactors.", SubagentType: "general-purpose", Responsibility: "implement"},
			{Name: "release-check", Description: "Confirm final commands, changed files, and handoff readiness.", SubagentType: "Verification", Responsibility: "qa"},
		}
	case "integration_hardening":
		return []autonomousLaneIn{
			{Name: "system-engineer", Description: "Map integration boundaries, config, persistence, and failure modes.", SubagentType: "Plan", Responsibility: "architecture"},
			{Name: "implementer", Description: "Implement integration and hardening work in scoped increments.", SubagentType: "general-purpose", Responsibility: "implement"},
			{Name: "qa", Description: "Verify integration behavior, error handling, and recovery paths.", SubagentType: "Verification", Responsibility: "qa"},
			{Name: "reviewer", Description: "Review operational risks, compatibility, and missing tests.", SubagentType: "Verification", Responsibility: "review"},
			{Name: "docs", Description: "Document configuration, operations, and migration notes.", SubagentType: "general-purpose", Responsibility: "docs"},
		}
	case "security":
		return []autonomousLaneIn{
			{Name: "security-auditor", Description: "Inspect trust boundaries, permissions, secrets, and abuse cases.", SubagentType: "Verification", Responsibility: "review"},
			{Name: "implementer", Description: "Apply scoped security fixes and validation behavior.", SubagentType: "general-purpose", Responsibility: "implement"},
			{Name: "qa", Description: "Verify negative paths, permission boundaries, and regression coverage.", SubagentType: "Verification", Responsibility: "qa"},
			{Name: "reviewer", Description: "Review residual security risks and required follow-ups.", SubagentType: "Verification", Responsibility: "review"},
		}
	case "ui":
		return []autonomousLaneIn{
			{Name: "ui-researcher", Description: "Inspect current UI patterns, states, and interaction constraints.", SubagentType: "Explore", Responsibility: "research", HasImageInput: true},
			{Name: "ui-implementer", Description: "Implement the UI behavior with responsive layout and stable states.", SubagentType: "general-purpose", Responsibility: "implement"},
			{Name: "qa", Description: "Verify UI behavior, screenshots where available, and edge states.", SubagentType: "Verification", Responsibility: "qa", HasImageInput: true},
			{Name: "reviewer", Description: "Review UX consistency, accessibility risks, and regressions.", SubagentType: "Verification", Responsibility: "review", HasImageInput: true},
		}
	case "performance":
		return []autonomousLaneIn{
			{Name: "profiler", Description: "Find bottlenecks and concurrency opportunities with evidence.", SubagentType: "Explore", Responsibility: "research"},
			{Name: "optimizer", Description: "Implement focused performance and concurrency improvements.", SubagentType: "general-purpose", Responsibility: "implement"},
			{Name: "qa", Description: "Verify correctness, race risks, and benchmark or timing evidence.", SubagentType: "Verification", Responsibility: "qa"},
			{Name: "reviewer", Description: "Review algorithmic tradeoffs and operational risks.", SubagentType: "Verification", Responsibility: "review"},
		}
	case "documentation":
		return []autonomousLaneIn{
			{Name: "doc-researcher", Description: "Inspect implementation, commands, and user-facing behavior to document accurately.", SubagentType: "Explore", Responsibility: "research"},
			{Name: "doc-writer", Description: "Update documentation and examples in the appropriate files.", SubagentType: "general-purpose", Responsibility: "docs"},
			{Name: "reviewer", Description: "Verify docs against current behavior and flag stale claims.", SubagentType: "Verification", Responsibility: "review"},
		}
	default:
		return []autonomousLaneIn{
			{Name: "explorer", Description: "Map the codebase and identify files, risks, and implementation entry points.", SubagentType: "Explore", Responsibility: "research"},
			{Name: "implementer", Description: "Implement the requested phase work in the relevant files.", SubagentType: "general-purpose", Responsibility: "implement"},
			{Name: "qa", Description: "Run focused validation and inspect failures.", SubagentType: "Verification", Responsibility: "qa"},
			{Name: "reviewer", Description: "Review final changes for regressions, missing tests, and integration issues.", SubagentType: "Verification", Responsibility: "review"},
			{Name: "docs", Description: "Update documentation and migration notes when behavior changes.", SubagentType: "general-purpose", Responsibility: "docs"},
		}
	}
}

// automationLanePrompt implements the automation lane prompt operation.
func automationLanePrompt(baseObjective string, state automationState, profile automationTaskProfile, lane autonomousLaneIn) string {
	phase := automationPhaseText(state.Current)
	return fmt.Sprintf(`%s

Automation team profile:
- Kind: %s
- Complexity: %s
- Lane count: %d
%s

Current phase:
%s

Your lane:
- Name: %s
- Responsibility: %s

Worker/team contract:
- Treat this as one lane in an automatically planned team.
- Coordinate through changed files, explicit blockers, and verification notes.
- Do not undo another lane's work.
- Before broad grep/read scans, use knowledge graph tools when available:
  - Use knowledge_graph_status to check freshness.
  - Use knowledge_graph_update when the graph or embeddings are stale/missing and workspace-write tools are allowed.
  - Use knowledge_graph_architecture for architecture/discovery lanes.
  - Use knowledge_graph_related_context for implementation/research lanes.
  - Use knowledge_graph_impact and knowledge_graph_review_context for QA/reviewer lanes and changed-file verification.
- QA/reviewer lanes must map phase objective and plan items to evidence: files checked, commands run, result, residual risk, and satisfied/blocked/unverified status.
- Do not claim absolute "no bugs"; report only the reviewed scope. Blocking defects, failed checks, or unverified critical requirements prevent a pass recommendation.
- Keep the result production-focused for this phase.`, baseObjective, profile.Kind, profile.Complexity, profile.LaneCount, automationGraphPromptLine(profile.Graph), phase, lane.Name, lane.Description)
}

// automationGraphProfileForCWD implements the automation graph profile for cwd operation.
func automationGraphProfileForCWD(cwd string) *automationGraphProfile {
	stats, err := knowledgegraph.Status(cwd)
	if err != nil || !stats.Exists {
		return nil
	}
	return &automationGraphProfile{
		Exists:    true,
		Stale:     stats.Stale,
		NodeCount: stats.NodeCount,
		EdgeCount: stats.EdgeCount,
		BuiltAt:   stats.BuiltAt,
	}
}

// automationGraphPromptLine implements the automation graph prompt line operation.
func automationGraphPromptLine(profile *automationGraphProfile) string {
	if profile == nil || !profile.Exists {
		return "- Knowledge graph: not built; build or fall back to focused file/search tools when useful."
	}
	status := "fresh"
	if profile.Stale {
		status = "stale"
	}
	return fmt.Sprintf("- Knowledge graph: %s (%d nodes, %d edges).", status, profile.NodeCount, profile.EdgeCount)
}

// createAutomationWorkers implements the create automation workers operation.
func createAutomationWorkers(state automationState, profile automationTaskProfile) ([]string, error) {
	if profile.WorkerCount <= 0 {
		return nil, nil
	}
	ids := make([]string, 0, profile.WorkerCount)
	for i := 0; i < profile.WorkerCount; i++ {
		responsibility := "implement"
		switch {
		case profile.Kind == "architecture_discovery" && i == 0:
			responsibility = "architecture"
		case profile.Kind == "verification_release" || i%3 == 1:
			responsibility = "qa"
		case i%3 == 2:
			responsibility = "review"
		}
		description := fmt.Sprintf("%s worker %d for %s", responsibility, i+1, profile.Kind)
		prompt := automationPhaseText(state.Current)
		raw, err := handleWorkerCreate(mustJSON(map[string]interface{}{
			"cwd":                             state.CWD,
			"trusted_roots":                   []string{state.CWD},
			"auto_recover_prompt_misdelivery": true,
			"description":                     description,
			"prompt":                          prompt,
			"responsibility":                  responsibility,
			"complexity":                      profile.Complexity,
		}))
		if err != nil {
			return nil, err
		}
		var worker map[string]interface{}
		if json.Unmarshal([]byte(raw), &worker) != nil {
			continue
		}
		if id := stringValue(worker["worker_id"]); id != "" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// automationWorkerSnapshots implements the automation worker snapshots operation.
func automationWorkerSnapshots(workerIDs []string) []map[string]interface{} {
	workers := make([]map[string]interface{}, 0, len(workerIDs))
	for _, workerID := range workerIDs {
		raw, err := handleWorkerGet(mustJSON(map[string]interface{}{"worker_id": workerID}))
		if err != nil {
			workers = append(workers, map[string]interface{}{"worker_id": workerID, "status": "unknown", "error": err.Error()})
			continue
		}
		var worker map[string]interface{}
		if json.Unmarshal([]byte(raw), &worker) == nil {
			workers = append(workers, worker)
		}
	}
	return workers
}

// automationPhaseText implements the automation phase text operation.
func automationPhaseText(phase *automationPhase) string {
	if phase == nil {
		return ""
	}
	return strings.TrimSpace(strings.Join([]string{phase.Number, phase.Name, phase.Status}, " "))
}

// containsAny implements the contains any operation.
func containsAny(text string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

// countContainsAny implements the count contains any operation.
func countContainsAny(text string, needles ...string) int {
	count := 0
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			count++
		}
	}
	return count
}

// firstNonEmpty implements the first non empty operation.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// automationPhasePrompt implements the automation phase prompt operation.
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
- Report changed files, verification commands, blockers, remaining risks, and explicit evidence that the phase objective is satisfied.
- QA/review output must distinguish satisfied, blocked, and unverified plan items; unverified critical items cannot be treated as passed.

Automation run: %s
Mode: %s`, phaseLabel, phaseName, objective, state.PlanningDir, state.PlanningDir, state.RunID, mode)
}

// discoverAutomationPhases implements the discover automation phases operation.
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

// bootstrapAutomationPlanning implements the bootstrap automation planning operation.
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

// automationProjectName implements the automation project name operation.
func automationProjectName(cwd string) string {
	base := strings.TrimSpace(filepath.Base(cwd))
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "new project"
	}
	return base
}

// automationProjectSignals implements the automation project signals operation.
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

// automationProjectDocument implements the automation project document operation.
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

// automationRequirementsDocument implements the automation requirements document operation.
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

// automationRoadmapDocument implements the automation roadmap document operation.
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

// automationStateDocument implements the automation state document operation.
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

// parseRoadmapPhases implements the parse roadmap phases operation.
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

// parseRoadmapTableRow implements the parse roadmap table row operation.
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

// tableStatus implements the table status operation.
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

// cleanupPhaseName implements the cleanup phase name operation.
func cleanupPhaseName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.Trim(name, "`")
	name = strings.TrimSpace(strings.TrimPrefix(name, "-"))
	for _, marker := range []string{"✅", "[x]", "[X]"} {
		name = strings.TrimSpace(strings.ReplaceAll(name, marker, ""))
	}
	return name
}

// isAutomationComplete implements the is automation complete operation.
func isAutomationComplete(value string) bool {
	lower := strings.ToLower(value)
	return strings.Contains(value, "✅") || strings.Contains(lower, "[x]") || strings.Contains(lower, "complete") || strings.Contains(lower, "done")
}

// filterAutomationPhases implements the filter automation phases operation.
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

// nextAutomationPhase implements the next automation phase operation.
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

// automationPhaseLess implements the automation phase less operation.
func automationPhaseLess(left, right string) bool {
	leftNum, leftErr := strconv.ParseFloat(strings.TrimSpace(left), 64)
	rightNum, rightErr := strconv.ParseFloat(strings.TrimSpace(right), 64)
	if leftErr == nil && rightErr == nil {
		return leftNum < rightNum
	}
	return strings.TrimSpace(left) < strings.TrimSpace(right)
}

// phaseNumberEqual implements the phase number equal operation.
func phaseNumberEqual(left, right string) bool {
	return strings.EqualFold(strings.TrimSpace(left), strings.TrimSpace(right))
}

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
