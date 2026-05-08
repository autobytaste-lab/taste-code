package gateway

import "testing"

func TestBundledSuperpowerCatalogBrainstormingOrder(t *testing.T) {
	catalog := NewBundledSuperpowerCatalog()
	workflow, ok := catalog.Workflow("brainstorming")
	if !ok {
		t.Fatalf("brainstorming workflow not found")
	}
	want := []string{"context_explored", "visual_companion_decided", "clarifying_questions_complete", "approaches_proposed", "design_approved", "spec_written", "spec_committed", "spec_self_reviewed", "user_review_approved", "writing_plans_ready"}
	if len(workflow.Milestones) != len(want) {
		t.Fatalf("milestone length = %d want %d", len(workflow.Milestones), len(want))
	}
	for i, milestone := range workflow.Milestones {
		if milestone.ID != want[i] {
			t.Fatalf("milestone[%d] = %q want %q", i, milestone.ID, want[i])
		}
	}
}

func TestBundledSuperpowerCatalogRejectsUnknownSkill(t *testing.T) {
	catalog := NewBundledSuperpowerCatalog()
	if _, ok := catalog.Workflow("external-demo"); ok {
		t.Fatalf("external workflow should not be supported in v1")
	}
}
