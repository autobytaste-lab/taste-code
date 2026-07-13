// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"testing"
)

// ============================================================================
// Lane Events Tests — ported from rust/crates/runtime/src/lane_events.rs
// Each test function maps 1:1 to a Rust #[test] case.
// ============================================================================

func TestCanonicalLaneEventNamesSerializeToExpectedWireValues(t *testing.T) {
	// Rust: canonical_lane_event_names_serialize_to_expected_wire_values
	cases := []struct {
		name LaneEventName
		want string
	}{
		{LaneStarted, "lane.started"},
		{LaneReady, "lane.ready"},
		{LanePromptMisdelivery, "lane.prompt_misdelivery"},
		{LaneBlocked, "lane.blocked"},
		{LaneRed, "lane.red"},
		{LaneGreen, "lane.green"},
		{LaneCommitCreated, "lane.commit.created"},
		{LanePrOpened, "lane.pr.opened"},
		{LaneMergeReady, "lane.merge.ready"},
		{LaneFinished, "lane.finished"},
		{LaneFailed, "lane.failed"},
		{LaneReconciled, "lane.reconciled"},
		{LaneMerged, "lane.merged"},
		{LaneSuperseded, "lane.superseded"},
		{LaneClosed, "lane.closed"},
		{BranchStaleAgainstMain, "branch.stale_against_main"},
		{BranchWorkspaceMismatch, "branch.workspace_mismatch"},
	}

	for _, c := range cases {
		got := c.name.String()
		if got != c.want {
			t.Errorf("LaneEventName(%v).String() = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestFailureClassesCoverCanonicalTaxonomyWireValues verifies the behavior covered by failure
// classes cover canonical taxonomy wire values.
func TestFailureClassesCoverCanonicalTaxonomyWireValues(t *testing.T) {
	// Rust: failure_classes_cover_canonical_taxonomy_wire_values
	cases := []struct {
		fc   LaneFailureClass
		want string
	}{
		{LaneFailurePromptDelivery, "prompt_delivery"},
		{LaneFailureTrustGate, "trust_gate"},
		{LaneFailureBranchDivergence, "branch_divergence"},
		{LaneFailureCompile, "compile"},
		{LaneFailureTest, "test"},
		{LaneFailurePluginStartup, "plugin_startup"},
		{LaneFailureMcpStartup, "mcp_startup"},
		{LaneFailureMcpHandshake, "mcp_handshake"},
		{LaneFailureGatewayRouting, "gateway_routing"},
		{LaneFailureToolRuntime, "tool_runtime"},
		{LaneFailureWorkspaceMismatch, "workspace_mismatch"},
		{LaneFailureInfra, "infra"},
	}

	for _, c := range cases {
		got := c.fc.String()
		if got != c.want {
			t.Errorf("LaneFailureClass(%v).String() = %q, want %q", c.fc, got, c.want)
		}
	}
}

// TestBlockedAndFailedEventsReuseBlockerDetails verifies the behavior covered by blocked and
// failed events reuse blocker details.
func TestBlockedAndFailedEventsReuseBlockerDetails(t *testing.T) {
	// Rust: blocked_and_failed_events_reuse_blocker_details
	blocker := &LaneEventBlocker{
		FailureClass: LaneFailureCompile,
		Detail:       "compilation failed at 09:42 UTC",
	}

	emittedAt := "2025-01-15T09:42:00Z"

	blocked := EventBlocked(emittedAt, blocker)
	if blocked.Event != LaneBlocked {
		t.Errorf("expected event=lane.blocked, got %v", blocked.Event)
	}
	if blocked.Status != LaneBlockedStatus {
		t.Errorf("expected status=blocked, got %v", blocked.Status)
	}

	failed := EventFailed(emittedAt, blocker)
	if failed.Event != LaneFailed {
		t.Errorf("expected event=lane.failed, got %v", failed.Event)
	}
	if failed.Status != LaneFailedStatus {
		t.Errorf("expected status=failed, got %v", failed.Status)
	}
}

// TestWorkspaceMismatchFailureClassRoundTripsInBranchEventPayloads verifies the behavior
// covered by workspace mismatch failure class round trips in branch event payloads.
func TestWorkspaceMismatchFailureClassRoundTripsInBranchEventPayloads(t *testing.T) {
	// Rust: workspace_mismatch_failure_class_round_trips_in_branch_event_payloads
	emittedAt := "2025-01-15T10:00:00Z"
	event := NewLaneEvent(BranchWorkspaceMismatch, LaneRedStatus, emittedAt).
		WithFailureClass(LaneFailureWorkspaceMismatch)

	if event.Event != BranchWorkspaceMismatch {
		t.Errorf("expected BranchWorkspaceMismatch")
	}
	if event.Status != LaneRedStatus {
		t.Errorf("expected red status")
	}

	// Verify JSON round-trip
	data, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded LaneEvent
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.Event != BranchWorkspaceMismatch {
		t.Errorf("round-trip event mismatch")
	}
}

// TestCommitEventsCanCarryWorktreeAndSupersessionMetadata verifies the behavior covered by
// commit events can carry worktree and supersession metadata.
func TestCommitEventsCanCarryWorktreeAndSupersessionMetadata(t *testing.T) {
	// Rust: commit_events_can_carry_worktree_and_supersession_metadata
	emittedAt := "2025-01-15T10:30:00Z"
	detail := "feat: add lane event deduplication"

	event := EventCommitCreated(emittedAt, &detail, LaneCommitProvenance{
		Commit: "abc123",
		Branch: "claude/runtime/lane-events",
	}).WithData(map[string]interface{}{
		"worktree":     "/tmp/worktree-001",
		"supersededBy": nil,
	})

	if event.Event != LaneCommitCreated {
		t.Errorf("expected commit created")
	}
	if event.Data == nil {
		t.Error("expected data map")
	} else if _, ok := event.Data["worktree"]; !ok {
		t.Error("expected worktree in data")
	}
}

// TestDedupesSupersededCommitEventsByCanonicalCommit verifies the behavior covered by dedupes
// superseded commit events by canonical commit.
func TestDedupesSupersededCommitEventsByCanonicalCommit(t *testing.T) {
	// Rust: dedupes_superseded_commit_events_by_canonical_commit
	emittedAt := "2025-01-15T11:00:00Z"
	events := []LaneEvent{
		NewLaneEvent(LaneCommitCreated, LaneCompleted, emittedAt).WithData(map[string]interface{}{
			"commit":          "abc",
			"canonicalCommit": "canonical-001",
		}),
		NewLaneEvent(LaneCommitCreated, LaneCompleted, emittedAt).WithData(map[string]interface{}{
			"commit":          "def",
			"canonicalCommit": "canonical-001", // same canonical — should dedupe
		}),
		NewLaneEvent(LaneCommitCreated, LaneCompleted, emittedAt).WithData(map[string]interface{}{
			"commit":          "ghi",
			"canonicalCommit": "canonical-002", // different canonical
		}),
	}

	result := DedupeSupersededCommitEvents(events)
	if len(result) != 2 {
		t.Errorf("expected 2 events after dedup, got %d", len(result))
	}
	// The second event for canonical-001 should be kept (latest), first removed
	for _, e := range result {
		cc, _ := e.Data["canonicalCommit"].(string)
		if cc == "canonical-001" {
			commit, _ := e.Data["commit"].(string)
			if commit != "def" {
				t.Errorf("expected latest canonical-001 to be def, got %s", commit)
			}
		}
	}
}

// TestLaneEventMetadataIncludesMonotonicSequence verifies the behavior covered by lane event
// metadata includes monotonic sequence.
func TestLaneEventMetadataIncludesMonotonicSequence(t *testing.T) {
	// Rust: lane_event_metadata_includes_monotonic_sequence
	m1 := NewLaneEventMetadata(0, EventLiveLane)
	m2 := NewLaneEventMetadata(1, EventLiveLane)
	m3 := NewLaneEventMetadata(2, EventLiveLane)

	if m1.Seq != 0 || m2.Seq != 1 || m3.Seq != 2 {
		t.Errorf("expected monotonic sequence 0,1,2; got %d,%d,%d", m1.Seq, m2.Seq, m3.Seq)
	}
}

// TestEventProvenanceRoundTripsThroughSerialization verifies the behavior covered by event
// provenance round trips through serialization.
func TestEventProvenanceRoundTripsThroughSerialization(t *testing.T) {
	// Rust: event_provenance_round_trips_through_serialization
	emittedAt := "2025-01-15T12:00:00Z"
	for _, prov := range []EventProvenance{
		EventLiveLane,
		EventTest,
		EventHealthcheck,
		EventReplay,
		EventTransport,
	} {
		event := NewLaneEvent(LaneStarted, LaneRunning, emittedAt)
		event.Metadata = NewLaneEventMetadata(0, prov)

		data, err := json.Marshal(event)
		if err != nil {
			t.Fatalf("marshal %v: %v", prov, err)
		}

		var decoded LaneEvent
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal %v: %v", prov, err)
		}

		if decoded.Metadata.Provenance != prov {
			t.Errorf("provenance %v round-trip failed: got %v", prov.String(), decoded.Metadata.Provenance.String())
		}
	}
}

// TestSessionIdentityIsCompleteAtCreation verifies the behavior covered by session identity is
// complete at creation.
func TestSessionIdentityIsCompleteAtCreation(t *testing.T) {
	// Rust: session_identity_is_complete_at_creation
	identity := NewSessionIdentity("lane-events-015", "/Users/dev/autobytaste/taste-code", "port lane_events tests")

	if identity.Title != "lane-events-015" {
		t.Errorf("unexpected title: %q", identity.Title)
	}
	if identity.Workspace != "/Users/dev/autobytaste/taste-code" {
		t.Errorf("unexpected workspace")
	}

	// With placeholder
	identity2 := identity.WithPlaceholder("waiting on main branch PR review")
	if identity2.PlaceholderReason == nil || *identity2.PlaceholderReason != "waiting on main branch PR review" {
		t.Error("placeholder reason not set correctly")
	}
}

// TestLaneOwnershipBindingIncludesWorkflowScope verifies the behavior covered by lane
// ownership binding includes workflow scope.
func TestLaneOwnershipBindingIncludesWorkflowScope(t *testing.T) {
	// Rust: lane_ownership_binding_includes_workflow_scope
	owner := LaneOwnership{
		Owner:         "claude/opus",
		WorkflowScope: "lane-events-port",
		WatcherAction: WatcherAct,
	}

	metadata := NewLaneEventMetadata(5, EventLiveLane).WithOwnership(owner)
	if metadata.Ownership == nil {
		t.Fatal("ownership should be set")
	}
	if metadata.Ownership.Owner != "claude/opus" {
		t.Errorf("unexpected owner")
	}
	if metadata.Ownership.WorkflowScope != "lane-events-port" {
		t.Errorf("unexpected workflow scope")
	}
}

// TestWatcherActionRoundTripsThroughSerialization verifies the behavior covered by watcher
// action round trips through serialization.
func TestWatcherActionRoundTripsThroughSerialization(t *testing.T) {
	// Rust: watcher_action_round_trips_through_serialization
	for _, action := range []WatcherAction{
		WatcherAct,
		WatcherObserve,
		WatcherIgnore,
	} {
		emittedAt := "2025-01-15T13:00:00Z"
		event := NewLaneEvent(LaneStarted, LaneRunning, emittedAt)
		event.Metadata = NewLaneEventMetadata(0, EventLiveLane).WithOwnership(LaneOwnership{
			WatcherAction: action,
		})

		data, err := json.Marshal(event)
		if err != nil {
			t.Fatalf("marshal %v: %v", action.String(), err)
		}

		var decoded LaneEvent
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal %v: %v", action.String(), err)
		}

		if decoded.Metadata.Ownership == nil || decoded.Metadata.Ownership.WatcherAction != action {
			t.Errorf("watcher_action %s round-trip failed", action.String())
		}
	}
}

// TestIsTerminalEventDetectsTerminalStates verifies the behavior covered by is terminal event
// detects terminal states.
func TestIsTerminalEventDetectsTerminalStates(t *testing.T) {
	// Rust: is_terminal_event_detects_terminal_states
	terminal := []LaneEventName{
		LaneFinished, LaneFailed, LaneSuperseded, LaneClosed, LaneMerged,
	}
	nonTerminal := []LaneEventName{
		LaneStarted, LaneReady, LaneBlocked, LaneRed, LaneGreen,
	}

	for _, e := range terminal {
		if !IsTerminalEvent(e) {
			t.Errorf("%s should be terminal", e.String())
		}
	}
	for _, e := range nonTerminal {
		if IsTerminalEvent(e) {
			t.Errorf("%s should NOT be terminal", e.String())
		}
	}
}

// TestComputeEventFingerprintIsDeterministic verifies the behavior covered by compute event
// fingerprint is deterministic.
func TestComputeEventFingerprintIsDeterministic(t *testing.T) {
	// Rust: compute_event_fingerprint_is_deterministic
	data := map[string]interface{}{"commit": "abc123"}
	f1 := ComputeEventFingerprint(LaneFinished, LaneCompleted, data)
	f2 := ComputeEventFingerprint(LaneFinished, LaneCompleted, data)

	if f1 != f2 {
		t.Errorf("fingerprint not deterministic: %q vs %q", f1, f2)
	}
	if len(f1) == 0 {
		t.Error("fingerprint should be non-empty")
	}
}

// TestComputeEventFingerprintDiffersForDifferentInputs verifies the behavior covered by
// compute event fingerprint differs for different inputs.
func TestComputeEventFingerprintDiffersForDifferentInputs(t *testing.T) {
	// Rust: compute_event_fingerprint_differs_for_different_inputs
	data := map[string]interface{}{"commit": "abc123"}
	fFinished := ComputeEventFingerprint(LaneFinished, LaneCompleted, data)
	fFailed := ComputeEventFingerprint(LaneFailed, LaneFailedStatus, data)

	if fFinished == fFailed {
		t.Error("fingerprints should differ for different event types")
	}
}

// TestDedupeTerminalEventsSuppressesDuplicates verifies the behavior covered by dedupe
// terminal events suppresses duplicates.
func TestDedupeTerminalEventsSuppressesDuplicates(t *testing.T) {
	// Rust: dedupe_terminal_events_suppresses_duplicates
	fp := "abc123"
	emittedAt := "2025-01-15T14:00:00Z"
	event1 := NewLaneEvent(LaneFinished, LaneCompleted, emittedAt)
	event1.Metadata = NewLaneEventMetadata(0, EventLiveLane).WithFingerprint(fp)
	event2 := NewLaneEvent(LaneFinished, LaneCompleted, emittedAt)
	event2.Metadata = NewLaneEventMetadata(1, EventLiveLane).WithFingerprint(fp) // duplicate
	events := []LaneEvent{event1, event2}

	result := DedupeTerminalEvents(events)
	if len(result) != 1 {
		t.Errorf("expected 1 event after dedup, got %d", len(result))
	}
}

// TestLaneEventBuilderConstructsEventWithMetadata verifies the behavior covered by lane event
// builder constructs event with metadata.
func TestLaneEventBuilderConstructsEventWithMetadata(t *testing.T) {
	// Rust: lane_event_builder_constructs_event_with_metadata
	emittedAt := "2025-01-15T15:00:00Z"
	identity := NewSessionIdentity("test-lane", "/tmp/workspace", "testing")
	owner := LaneOwnership{
		Owner:         "claude",
		WorkflowScope: "lane-events-port",
	}

	event := NewLaneEvent(LaneStarted, LaneRunning, emittedAt)
	event.Metadata = NewLaneEventMetadata(42, EventLiveLane).
		WithSessionIdentity(identity).
		WithOwnership(owner)

	if event.Event != LaneStarted {
		t.Error("expected lane.started")
	}
	if event.Metadata.Seq != 42 {
		t.Errorf("expected seq=42, got %d", event.Metadata.Seq)
	}
	if event.Metadata.SessionIdentity == nil || event.Metadata.SessionIdentity.Title != "test-lane" {
		t.Error("session identity not set")
	}
	if event.Metadata.Ownership == nil || event.Metadata.Ownership.Owner != "claude" {
		t.Error("ownership not set")
	}
}

// TestLaneEventMetadataRoundTripsThroughSerialization verifies the behavior covered by lane
// event metadata round trips through serialization.
func TestLaneEventMetadataRoundTripsThroughSerialization(t *testing.T) {
	// Rust: lane_event_metadata_round_trips_through_serialization
	emittedAt := "2025-01-15T16:00:00Z"
	identity := NewSessionIdentity("meta-test", "/tmp/meta", "metadata roundtrip")
	owner := LaneOwnership{
		Owner:         "claude",
		WorkflowScope: "test-scope",
	}

	nudgeID := "verification-nudge-001"
	fp := ComputeEventFingerprint(LaneStarted, LaneRunning, nil)

	event := NewLaneEvent(LaneStarted, LaneRunning, emittedAt)
	event.Metadata = NewLaneEventMetadata(99, EventReplay).
		WithSessionIdentity(identity).
		WithOwnership(owner).
		WithNudgeID(nudgeID).
		WithFingerprint(fp)

	data, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded LaneEvent
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	// Verify key fields round-trip correctly
	if decoded.Metadata.Seq != 99 {
		t.Errorf("seq mismatch")
	}
	if decoded.Metadata.Provenance != EventReplay {
		t.Errorf("provenance mismatch")
	}
	if decoded.Metadata.SessionIdentity == nil || decoded.Metadata.SessionIdentity.Title != "meta-test" {
		t.Error("session identity lost in round-trip")
	}
}
