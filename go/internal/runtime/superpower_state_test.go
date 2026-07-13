// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import "testing"

// TestAutoByTastetateDefaultStatus verifies the behavior covered by AutoByTaste state default status.
func TestAutoByTastetateDefaultStatus(t *testing.T) {
	state := AutoByTastetate{}
	if state.IsActive() {
		t.Fatalf("zero state should not be active")
	}
	status := state.PublicStatus()
	if status.Active || status.Blocked || status.Status != AutoByTastetatusInactive {
		t.Fatalf("unexpected zero status: %+v", status)
	}
}

// TestActivateBundledBrainstormingGate verifies the behavior covered by activate bundled
// brainstorming gate.
func TestActivateBundledBrainstormingGate(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	if !state.IsActive() {
		t.Fatalf("brainstorming gate should be active")
	}
	if state.Skill != "brainstorming" {
		t.Fatalf("skill = %q", state.Skill)
	}
	if state.SourceType != AutoByTasteourceBundled {
		t.Fatalf("source type = %q", state.SourceType)
	}
	if state.Gate != AutoByTasteGateBrainstorming {
		t.Fatalf("gate = %q", state.Gate)
	}
	if !state.Blocked {
		t.Fatalf("brainstorming should block implementation")
	}
	if state.NextRequired == "" {
		t.Fatalf("next required should be populated")
	}
}

// TestAutoByTasteMilestonesClearBrainstormingGate verifies the behavior covered by AutoByTaste
// milestones clear brainstorming gate.
func TestAutoByTasteMilestonesClearBrainstormingGate(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	for _, milestone := range []AutoByTasteMilestone{
		MilestoneContextExplored,
		MilestoneVisualCompanionDecided,
		MilestoneClarifyingQuestionsComplete,
		MilestoneApproachesProposed,
		MilestoneDesignApproved,
		MilestoneSpecWritten,
		MilestoneSpecCommitted,
		MilestoneSpecSelfReviewed,
		MilestoneUserReviewApproved,
	} {
		state.MarkMilestone(milestone)
	}
	if state.Status != AutoByTastetatusCleared {
		t.Fatalf("status = %q", state.Status)
	}
	if state.Blocked {
		t.Fatalf("gate should not be blocked after approval")
	}
	if !state.MilestoneComplete(MilestoneWritingPlansReady) {
		t.Fatalf("writing plans should be ready")
	}
}

// TestAutoByTasteBlocksImplementationIntent verifies the behavior covered by AutoByTaste blocks
// implementation intent.
func TestAutoByTasteBlocksImplementationIntent(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	result := state.CheckAssistantText("I’ll implement this now by editing internal/runtime/conversation.go.")
	if !result.Blocked {
		t.Fatalf("expected assistant text to be blocked")
	}
	if result.NextRequired == "" || result.Message == "" {
		t.Fatalf("block result should explain next step: %+v", result)
	}
}

// TestAutoByTastetateSessionRoundTrip verifies the behavior covered by AutoByTaste state
// session round trip.
func TestAutoByTastetateSessionRoundTrip(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	state.MarkMilestone(MilestoneContextExplored)
	persisted := state.ToSessionState()
	loaded := AutoByTastetateFromSession(persisted)
	if loaded.Skill != state.Skill || loaded.Gate != state.Gate {
		t.Fatalf("round trip mismatch: %+v vs %+v", loaded, state)
	}
	if !loaded.MilestoneComplete(MilestoneContextExplored) {
		t.Fatalf("milestone did not round trip")
	}
}

// TestAutoByTasteInfersSpecWrite verifies the behavior covered by AutoByTaste infers spec write.
func TestAutoByTasteInfersSpecWrite(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	state.InferFromToolResult("write_file", `{"path":"docs/AutoByTaste/specs/2026-05-08-demo-design.md"}`, "")
	if !state.MilestoneComplete(MilestoneSpecWritten) {
		t.Fatalf("spec write not inferred")
	}
	if state.SpecPath != "docs/AutoByTaste/specs/2026-05-08-demo-design.md" {
		t.Fatalf("spec path = %q", state.SpecPath)
	}
}

// TestAutoByTasteInfersUserApprovalAfterSpecCommit verifies the behavior covered by AutoByTaste
// infers user approval after spec commit.
func TestAutoByTasteInfersUserApprovalAfterSpecCommit(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	state.MarkMilestone(MilestoneSpecWritten)
	state.MarkMilestone(MilestoneSpecCommitted)
	state.MarkMilestone(MilestoneSpecSelfReviewed)
	if !state.InferFromUserText("approved, proceed") {
		t.Fatalf("approval should be inferred")
	}
	if state.Status != AutoByTastetatusCleared {
		t.Fatalf("status = %q", state.Status)
	}
}

// TestAutoByTasteInfersSpecCommitAndSelfReview verifies the behavior covered by AutoByTaste
// infers spec commit and self review.
func TestAutoByTasteInfersSpecCommitAndSelfReview(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	state.MarkMilestone(MilestoneSpecWritten)
	state.InferFromToolResult(
		"bash",
		`{"command":"git add docs/AutoByTaste/specs/2026-05-08-demo-design.md && git commit -m 'docs: add demo spec'"}`,
		"[codex/go 1a2b3c4d] docs: add demo spec\n 1 file changed",
	)
	if !state.MilestoneComplete(MilestoneSpecCommitted) {
		t.Fatalf("spec commit not inferred")
	}
	if state.SpecCommit != "1a2b3c4d" {
		t.Fatalf("commit hash = %q", state.SpecCommit)
	}
	state.InferFromToolResult("bash", "self-review completeness scan", "No placeholder issues found.")
	if !state.MilestoneComplete(MilestoneSpecSelfReviewed) {
		t.Fatalf("self review not inferred")
	}
	if state.Status != AutoByTastetatusAwaitingUserReview {
		t.Fatalf("status = %q", state.Status)
	}
}

// TestNewTransformerAutoByTastetate verifies the behavior covered by new transformer AutoByTaste state.
func TestNewTransformerAutoByTastetate(t *testing.T) {
	state := NewTransformerAutoByTastetate(" build pairing recovery ")
	if !state.IsActive() {
		t.Fatalf("transformer state should be active")
	}
	if state.Mode != AutoByTasteModeTransformer {
		t.Fatalf("mode = %q", state.Mode)
	}
	if state.Requirement != "build pairing recovery" {
		t.Fatalf("requirement = %q", state.Requirement)
	}
	if !state.AutoClearSpecGate {
		t.Fatalf("AutoClearSpecGate should be true")
	}
	if state.WorkflowStage != AutoByTastetageSpec {
		t.Fatalf("workflow stage = %q", state.WorkflowStage)
	}
	if state.Skill != "brainstorming" || state.Gate != AutoByTasteGateBrainstorming {
		t.Fatalf("unexpected skill/gate: %q %q", state.Skill, state.Gate)
	}
	if len(state.SelectedSkills) == 0 {
		t.Fatalf("selected skills should be populated")
	}
}

// TestTransformerAutoClearsAfterSpecCommitAndSelfReview verifies the behavior covered by
// transformer auto clears after spec commit and self review.
func TestTransformerAutoClearsAfterSpecCommitAndSelfReview(t *testing.T) {
	state := NewTransformerAutoByTastetate("build thing")
	state.MarkMilestone(MilestoneSpecWritten)
	state.MarkMilestone(MilestoneSpecCommitted)
	state.MarkMilestone(MilestoneSpecSelfReviewed)

	if state.Status != AutoByTastetatusCleared {
		t.Fatalf("status = %q", state.Status)
	}
	if state.Blocked {
		t.Fatalf("transformer gate should be unblocked")
	}
	if !state.MilestoneComplete(MilestoneUserReviewApproved) {
		t.Fatalf("user review should be auto-approved")
	}
	if !state.MilestoneComplete(MilestoneWritingPlansReady) {
		t.Fatalf("writing plans should be ready")
	}
	if state.WorkflowStage != AutoByTastetagePlanning {
		t.Fatalf("workflow stage = %q", state.WorkflowStage)
	}
}

// TestNormalBrainstormingStillWaitsForUserReview verifies the behavior covered by normal
// brainstorming still waits for user review.
func TestNormalBrainstormingStillWaitsForUserReview(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	state.MarkMilestone(MilestoneSpecWritten)
	state.MarkMilestone(MilestoneSpecCommitted)
	state.MarkMilestone(MilestoneSpecSelfReviewed)

	if state.Status != AutoByTastetatusAwaitingUserReview {
		t.Fatalf("status = %q", state.Status)
	}
	if !state.Blocked {
		t.Fatalf("normal brainstorming should still be blocked")
	}
	if state.MilestoneComplete(MilestoneUserReviewApproved) {
		t.Fatalf("normal brainstorming must not auto-approve user review")
	}
}

// TestTransformerAutoByTastetateSessionRoundTrip verifies the behavior covered by transformer
// AutoByTaste state session round trip.
func TestTransformerAutoByTastetateSessionRoundTrip(t *testing.T) {
	state := NewTransformerAutoByTastetate("build transformer")
	state.MarkMilestone(MilestoneContextExplored)
	loaded := AutoByTastetateFromSession(state.ToSessionState())

	if loaded.Mode != AutoByTasteModeTransformer {
		t.Fatalf("mode = %q", loaded.Mode)
	}
	if loaded.Requirement != "build transformer" {
		t.Fatalf("requirement = %q", loaded.Requirement)
	}
	if !loaded.AutoClearSpecGate {
		t.Fatalf("auto-clear flag lost")
	}
	if loaded.WorkflowStage != AutoByTastetageSpec {
		t.Fatalf("workflow stage = %q", loaded.WorkflowStage)
	}
	if len(loaded.SelectedSkills) != len(state.SelectedSkills) {
		t.Fatalf("selected skills length = %d", len(loaded.SelectedSkills))
	}
	if !loaded.MilestoneComplete(MilestoneContextExplored) {
		t.Fatalf("milestone lost")
	}
}
