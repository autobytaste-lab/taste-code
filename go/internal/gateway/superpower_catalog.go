package gateway

import "strings"

type SuperpowerCatalog struct {
	workflows map[string]SuperpowerWorkflow
	actions   []SuperpowerAction
}

type SuperpowerWorkflow struct {
	Skill       string
	SourceType  SuperpowerSourceType
	SourcePath  string
	Gate        SuperpowerGate
	Milestones  []SuperpowerMilestoneSpec
	Description string
}

type SuperpowerMilestoneSpec struct {
	ID               string   `json:"id"`
	Label            string   `json:"label"`
	ArtifactEvidence bool     `json:"artifact_evidence"`
	Prerequisites    []string `json:"prerequisites,omitempty"`
}

// NewBundledSuperpowerCatalog constructs and returns bundled superpower catalog.
func NewBundledSuperpowerCatalog() *SuperpowerCatalog {
	brainstorming := SuperpowerWorkflow{
		Skill:       "brainstorming",
		SourceType:  SuperpowerSourceBundled,
		SourcePath:  "/Users/dev/autobytaste/taste-code/go/plugins/superpower/assets/skills/brainstorming/SKILL.md",
		Gate:        SuperpowerGateBrainstorming,
		Description: "Refine an idea into an approved design before implementation.",
		Milestones: []SuperpowerMilestoneSpec{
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
	return &SuperpowerCatalog{
		workflows: map[string]SuperpowerWorkflow{brainstorming.Skill: brainstorming},
		actions: []SuperpowerAction{
			{ID: "start_brainstorming", Label: "Start brainstorming", Skill: "brainstorming", Description: brainstorming.Description},
			{ID: "run_writing_plans", Label: "Run writing-plans", Skill: "writing-plans", Description: "Create a detailed implementation plan after design approval."},
			{ID: "run_systematic_debugging", Label: "Run systematic-debugging", Skill: "systematic-debugging", Description: "Investigate an issue from symptoms to root cause."},
		},
	}
}

// SuperpowerCatalog.Workflow implements the workflow operation for the SuperpowerCatalog receiver.
func (c *SuperpowerCatalog) Workflow(skill string) (SuperpowerWorkflow, bool) {
	if c == nil {
		return SuperpowerWorkflow{}, false
	}
	workflow, ok := c.workflows[strings.TrimSpace(skill)]
	return workflow, ok
}

// SuperpowerCatalog.Actions implements the actions operation for the SuperpowerCatalog receiver.
func (c *SuperpowerCatalog) Actions() []SuperpowerAction {
	if c == nil {
		return nil
	}
	out := make([]SuperpowerAction, len(c.actions))
	copy(out, c.actions)
	return out
}

// SuperpowerWorkflow.Milestone implements the milestone operation for the SuperpowerWorkflow receiver.
func (w SuperpowerWorkflow) Milestone(id string) (SuperpowerMilestoneSpec, bool) {
	for _, milestone := range w.Milestones {
		if milestone.ID == id {
			return milestone, true
		}
	}
	return SuperpowerMilestoneSpec{}, false
}
