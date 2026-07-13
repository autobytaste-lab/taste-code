// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Automation phase profiling, lane selection, and worker setup.
package runtime

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/knowledgegraph"
)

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
