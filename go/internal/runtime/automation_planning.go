// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Automation planning bootstrap, roadmap parsing, and phase selection.
package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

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
