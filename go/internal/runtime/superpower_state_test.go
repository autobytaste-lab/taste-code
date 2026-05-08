package runtime

import "testing"

func TestSuperpowerStateDefaultStatus(t *testing.T) {
	state := SuperpowerState{}
	if state.IsActive() {
		t.Fatalf("zero state should not be active")
	}
	status := state.PublicStatus()
	if status.Active || status.Blocked || status.Status != SuperpowerStatusInactive {
		t.Fatalf("unexpected zero status: %+v", status)
	}
}

func TestActivateBundledBrainstormingGate(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	if !state.IsActive() {
		t.Fatalf("brainstorming gate should be active")
	}
	if state.Skill != "brainstorming" {
		t.Fatalf("skill = %q", state.Skill)
	}
	if state.SourceType != SuperpowerSourceBundled {
		t.Fatalf("source type = %q", state.SourceType)
	}
	if state.Gate != SuperpowerGateBrainstorming {
		t.Fatalf("gate = %q", state.Gate)
	}
	if !state.Blocked {
		t.Fatalf("brainstorming should block implementation")
	}
	if state.NextRequired == "" {
		t.Fatalf("next required should be populated")
	}
}

func TestSuperpowerMilestonesClearBrainstormingGate(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	for _, milestone := range []SuperpowerMilestone{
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
	if state.Status != SuperpowerStatusCleared {
		t.Fatalf("status = %q", state.Status)
	}
	if state.Blocked {
		t.Fatalf("gate should not be blocked after approval")
	}
	if !state.MilestoneComplete(MilestoneWritingPlansReady) {
		t.Fatalf("writing plans should be ready")
	}
}

func TestSuperpowerBlocksImplementationIntent(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	result := state.CheckAssistantText("I’ll implement this now by editing internal/runtime/conversation.go.")
	if !result.Blocked {
		t.Fatalf("expected assistant text to be blocked")
	}
	if result.NextRequired == "" || result.Message == "" {
		t.Fatalf("block result should explain next step: %+v", result)
	}
}

func TestSuperpowerStateSessionRoundTrip(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	state.MarkMilestone(MilestoneContextExplored)
	persisted := state.ToSessionState()
	loaded := SuperpowerStateFromSession(persisted)
	if loaded.Skill != state.Skill || loaded.Gate != state.Gate {
		t.Fatalf("round trip mismatch: %+v vs %+v", loaded, state)
	}
	if !loaded.MilestoneComplete(MilestoneContextExplored) {
		t.Fatalf("milestone did not round trip")
	}
}

func TestSuperpowerInfersSpecWrite(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	state.InferFromToolResult("write_file", `{"path":"docs/superpowers/specs/2026-05-08-demo-design.md"}`, "")
	if !state.MilestoneComplete(MilestoneSpecWritten) {
		t.Fatalf("spec write not inferred")
	}
	if state.SpecPath != "docs/superpowers/specs/2026-05-08-demo-design.md" {
		t.Fatalf("spec path = %q", state.SpecPath)
	}
}

func TestSuperpowerInfersUserApprovalAfterSpecCommit(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	state.MarkMilestone(MilestoneSpecWritten)
	state.MarkMilestone(MilestoneSpecCommitted)
	state.MarkMilestone(MilestoneSpecSelfReviewed)
	if !state.InferFromUserText("approved, proceed") {
		t.Fatalf("approval should be inferred")
	}
	if state.Status != SuperpowerStatusCleared {
		t.Fatalf("status = %q", state.Status)
	}
}

func TestSuperpowerInfersSpecCommitAndSelfReview(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	state.MarkMilestone(MilestoneSpecWritten)
	state.InferFromToolResult(
		"bash",
		`{"command":"git add docs/superpowers/specs/2026-05-08-demo-design.md && git commit -m 'docs: add demo spec'"}`,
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
	if state.Status != SuperpowerStatusAwaitingUserReview {
		t.Fatalf("status = %q", state.Status)
	}
}
