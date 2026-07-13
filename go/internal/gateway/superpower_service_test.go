// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"testing"
	"time"
)

// TestBundledAutoByTasteCatalogBrainstormingOrder verifies the behavior covered by bundled
// AutoByTaste catalog brainstorming order.
func TestBundledAutoByTasteCatalogBrainstormingOrder(t *testing.T) {
	catalog := NewBundledAutoByTasteCatalog()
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

// TestBundledAutoByTasteCatalogRejectsUnknownSkill verifies the behavior covered by bundled
// AutoByTaste catalog rejects unknown skill.
func TestBundledAutoByTasteCatalogRejectsUnknownSkill(t *testing.T) {
	catalog := NewBundledAutoByTasteCatalog()
	if _, ok := catalog.Workflow("external-demo"); ok {
		t.Fatalf("external workflow should not be supported in v1")
	}
}

// TestAutoByTasteerviceStartsBrainstormingPerProject verifies the behavior covered by
// AutoByTaste service starts brainstorming per project.
func TestAutoByTasteerviceStartsBrainstormingPerProject(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1700000000, 0).UTC()
	repo := NewMemoryRepository()
	service := NewAutoByTasteervice(repo, NewBundledAutoByTasteCatalog(), NewAuditService(repo, func() time.Time { return now }, 0), func() time.Time { return now })
	state, err := service.StartProjectWorkflow(ctx, ProjectID("proj-1"), "brainstorming", "make sign-in easier")
	if err != nil {
		t.Fatalf("StartProjectWorkflow: %v", err)
	}
	if !state.Active || state.Skill != "brainstorming" || state.Status != AutoByTastetatusActive || !state.Blocked || state.NextRequired != "context_explored" {
		t.Fatalf("unexpected state: %#v", state)
	}
	if state.Milestones["context_explored"] {
		t.Fatalf("first milestone should start incomplete")
	}
	if state.Requirement != "make sign-in easier" {
		t.Fatalf("requirement = %q", state.Requirement)
	}
}

// TestAutoByTasteerviceRejectsOutOfOrderMilestone verifies the behavior covered by AutoByTaste
// service rejects out of order milestone.
func TestAutoByTasteerviceRejectsOutOfOrderMilestone(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1700000000, 0).UTC()
	repo := NewMemoryRepository()
	service := NewAutoByTasteervice(repo, NewBundledAutoByTasteCatalog(), NewAuditService(repo, func() time.Time { return now }, 0), func() time.Time { return now })
	_, _ = service.StartProjectWorkflow(ctx, ProjectID("proj-1"), "brainstorming", "")
	_, err := service.RequestMilestone(ctx, ProjectID("proj-1"), AutoByTasteMilestoneRequest{Milestone: "design_approved"})
	if err == nil {
		t.Fatalf("expected validation error")
	}
	validation, ok := err.(AutoByTasteValidationError)
	if !ok {
		t.Fatalf("expected AutoByTasteValidationError, got %T", err)
	}
	if validation.Code != "AutoByTaste_milestone_blocked" || len(validation.MissingPrerequisites) == 0 {
		t.Fatalf("unexpected validation: %#v", validation)
	}
}

// TestAutoByTasteerviceRequiresEvidenceForSpecWritten verifies the behavior covered by
// AutoByTaste service requires evidence for spec written.
func TestAutoByTasteerviceRequiresEvidenceForSpecWritten(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1700000000, 0).UTC()
	repo := NewMemoryRepository()
	service := NewAutoByTasteervice(repo, NewBundledAutoByTasteCatalog(), nil, func() time.Time { return now })
	_, _ = service.StartProjectWorkflow(ctx, ProjectID("proj-1"), "brainstorming", "")
	for _, milestone := range []string{"context_explored", "visual_companion_decided", "clarifying_questions_complete", "approaches_proposed", "design_approved"} {
		if _, err := service.RequestMilestone(ctx, ProjectID("proj-1"), AutoByTasteMilestoneRequest{Milestone: milestone}); err != nil {
			t.Fatalf("RequestMilestone(%s): %v", milestone, err)
		}
	}
	_, err := service.RequestMilestone(ctx, ProjectID("proj-1"), AutoByTasteMilestoneRequest{Milestone: "spec_written"})
	if err == nil {
		t.Fatalf("expected evidence error")
	}
	validation := err.(AutoByTasteValidationError)
	if validation.Code != "AutoByTaste_evidence_required" {
		t.Fatalf("code = %q", validation.Code)
	}
}

// TestAutoByTasteerviceApprovalClearsGateAndPublishesEvent verifies the behavior covered by
// AutoByTaste service approval clears gate and publishes event.
func TestAutoByTasteerviceApprovalClearsGateAndPublishesEvent(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1700000000, 0).UTC()
	repo := NewMemoryRepository()
	service := NewAutoByTasteervice(repo, NewBundledAutoByTasteCatalog(), nil, func() time.Time { return now })
	_, _ = service.StartProjectWorkflow(ctx, ProjectID("proj-1"), "brainstorming", "")
	events, cancel := service.SubscribeProject(ctx, ProjectID("proj-1"))
	defer cancel()
	for _, request := range []AutoByTasteMilestoneRequest{
		{Milestone: "context_explored"},
		{Milestone: "visual_companion_decided"},
		{Milestone: "clarifying_questions_complete"},
		{Milestone: "approaches_proposed"},
		{Milestone: "design_approved"},
		{Milestone: "spec_written", SpecPath: "docs/AutoByTaste/specs/demo-design.md"},
		{Milestone: "spec_committed", SpecCommit: "abcdef1"},
		{Milestone: "spec_self_reviewed", Note: "No placeholders, contradictions, ambiguity, or scope issues found."},
	} {
		if _, err := service.RequestMilestone(ctx, ProjectID("proj-1"), request); err != nil {
			t.Fatalf("RequestMilestone(%s): %v", request.Milestone, err)
		}
	}
	state, err := service.ApproveUserReview(ctx, ProjectID("proj-1"), "approved")
	if err != nil {
		t.Fatalf("ApproveUserReview: %v", err)
	}
	if state.Status != AutoByTastetatusCleared || state.Blocked || !state.Milestones["writing_plans_ready"] {
		t.Fatalf("unexpected approved state: %#v", state)
	}
	select {
	case event := <-events:
		if event.Type != "AutoByTaste_state_changed" || event.State.ProjectID != "proj-1" {
			t.Fatalf("unexpected event: %#v", event)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for AutoByTaste event")
	}
}

// TestAutoByTasteerviceTransformerModePayloadStartsBrainstorming verifies the behavior covered
// by AutoByTaste service transformer mode payload starts brainstorming.
func TestAutoByTasteerviceTransformerModePayloadStartsBrainstorming(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	service := NewAutoByTasteervice(repo, NewBundledAutoByTasteCatalog(), nil, func() time.Time {
		return time.Unix(1700000000, 0).UTC()
	})

	state, err := service.StartProjectWorkflowWithMode(ctx, ProjectID("proj-mode"), "brainstorming", "build pairing recovery", "transformer")
	if err != nil {
		t.Fatalf("StartProjectWorkflowWithMode: %v", err)
	}
	if state.Skill != "brainstorming" || state.Mode != "transformer" {
		t.Fatalf("unexpected transformer state: %#v", state)
	}
	if state.Requirement != "build pairing recovery" || !state.AutoClearSpecGate || state.WorkflowStage != "spec" {
		t.Fatalf("transformer metadata missing: %#v", state)
	}
}

// TestAutoByTasteerviceTransformerAutoClearsUserReview verifies the behavior covered by
// AutoByTaste service transformer auto clears user review.
func TestAutoByTasteerviceTransformerAutoClearsUserReview(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	projectID := ProjectID("proj-transformer")
	service := NewAutoByTasteervice(repo, NewBundledAutoByTasteCatalog(), nil, func() time.Time {
		return time.Unix(1700000000, 0).UTC()
	})

	state, err := service.StartProjectWorkflow(ctx, projectID, "transformer", "build pairing recovery")
	if err != nil {
		t.Fatalf("StartProjectWorkflow: %v", err)
	}
	if state.Mode != "transformer" {
		t.Fatalf("mode = %q", state.Mode)
	}
	if state.Requirement != "build pairing recovery" {
		t.Fatalf("requirement = %q", state.Requirement)
	}

	for _, req := range []AutoByTasteMilestoneRequest{
		{Milestone: "context_explored"},
		{Milestone: "visual_companion_decided"},
		{Milestone: "clarifying_questions_complete"},
		{Milestone: "approaches_proposed"},
		{Milestone: "design_approved"},
		{Milestone: "spec_written", SpecPath: "docs/AutoByTaste/specs/2026-05-09-demo-design.md"},
		{Milestone: "spec_committed", SpecCommit: "abc1234"},
		{Milestone: "spec_self_reviewed", Note: "self-review passed"},
	} {
		state, err = service.RequestMilestone(ctx, projectID, req)
		if err != nil {
			t.Fatalf("RequestMilestone(%s): %v", req.Milestone, err)
		}
	}

	if state.Status != AutoByTastetatusCleared {
		t.Fatalf("status = %q", state.Status)
	}
	if state.Blocked {
		t.Fatalf("transformer state should be unblocked")
	}
	if !state.Milestones["user_review_approved"] || !state.Milestones["writing_plans_ready"] {
		t.Fatalf("auto-clear milestones missing: %#v", state.Milestones)
	}
	if state.WorkflowStage != "planning" {
		t.Fatalf("workflow stage = %q", state.WorkflowStage)
	}
}
