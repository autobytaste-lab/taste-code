// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import "strings"

type AutoByTasteCatalog struct {
	workflows map[string]AutoByTasteWorkflow
	actions   []AutoByTasteAction
}

type AutoByTasteWorkflow struct {
	Skill       string
	SourceType  AutoByTasteourceType
	SourcePath  string
	Gate        AutoByTasteGate
	Milestones  []AutoByTasteMilestoneSpec
	Description string
}

type AutoByTasteMilestoneSpec struct {
	ID               string   `json:"id"`
	Label            string   `json:"label"`
	ArtifactEvidence bool     `json:"artifact_evidence"`
	Prerequisites    []string `json:"prerequisites,omitempty"`
}

// NewBundledAutoByTasteCatalog constructs and returns bundled AutoByTaste catalog.
func NewBundledAutoByTasteCatalog() *AutoByTasteCatalog {
	brainstorming := AutoByTasteWorkflow{
		Skill:       "brainstorming",
		SourceType:  AutoByTasteourceBundled,
		SourcePath:  "/Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/brainstorming/SKILL.md",
		Gate:        AutoByTasteGateBrainstorming,
		Description: "Refine an idea into an approved design before implementation.",
		Milestones: []AutoByTasteMilestoneSpec{
			{ID: "context_explored", Label: "Context explored"},
			{ID: "visual_companion_decided", Label: "Visual companion decided", Prerequisites: []string{"context_explored"}},
			{ID: "clarifying_questions_complete", Label: "Clarifying questions complete", Prerequisites: []string{"visual_companion_decided"}},
			{ID: "approaches_proposed", Label: "Approaches proposed", Prerequisites: []string{"clarifying_questions_complete"}},
			{ID: "design_approved", Label: "Design approved", Prerequisites: []string{"approaches_proposed"}},
			{ID: "spec_written", Label: "Spec written", ArtifactEvidence: true, Prerequisites: []string{"design_approved"}},
			{ID: "spec_committed", Label: "Spec committed", ArtifactEvidence: true, Prerequisites: []string{"spec_written"}},
			{ID: "spec_self_reviewed", Label: "Spec self-reviewed", ArtifactEvidence: true, Prerequisites: []string{"spec_committed"}},
			{ID: "user_review_approved", Label: "User review approved", Prerequisites: []string{"spec_written", "spec_committed", "spec_self_reviewed"}},
			{ID: "writing_plans_ready", Label: "Writing plans ready", Prerequisites: []string{"user_review_approved"}},
		},
	}
	return &AutoByTasteCatalog{
		workflows: map[string]AutoByTasteWorkflow{brainstorming.Skill: brainstorming},
		actions: []AutoByTasteAction{
			{ID: "start_brainstorming", Label: "Start brainstorming", Skill: "brainstorming", Description: brainstorming.Description},
			{ID: "run_writing_plans", Label: "Run writing-plans", Skill: "writing-plans", Description: "Create a detailed implementation plan after design approval."},
			{ID: "run_systematic_debugging", Label: "Run systematic-debugging", Skill: "systematic-debugging", Description: "Investigate an issue from symptoms to root cause."},
		},
	}
}

// AutoByTasteCatalog.Workflow implements the workflow operation for the AutoByTasteCatalog receiver.
func (c *AutoByTasteCatalog) Workflow(skill string) (AutoByTasteWorkflow, bool) {
	if c == nil {
		return AutoByTasteWorkflow{}, false
	}
	workflow, ok := c.workflows[strings.TrimSpace(skill)]
	return workflow, ok
}

// AutoByTasteCatalog.Actions implements the actions operation for the AutoByTasteCatalog receiver.
func (c *AutoByTasteCatalog) Actions() []AutoByTasteAction {
	if c == nil {
		return nil
	}
	out := make([]AutoByTasteAction, len(c.actions))
	copy(out, c.actions)
	return out
}

// AutoByTasteWorkflow.Milestone implements the milestone operation for the AutoByTasteWorkflow receiver.
func (w AutoByTasteWorkflow) Milestone(id string) (AutoByTasteMilestoneSpec, bool) {
	for _, milestone := range w.Milestones {
		if milestone.ID == id {
			return milestone, true
		}
	}
	return AutoByTasteMilestoneSpec{}, false
}
