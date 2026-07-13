// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"encoding/json"
	"strings"
	"testing"
)

// ============================================================================
// Recovery Recipes Tests — ported from rust/crates/runtime/src/recovery_recipes.rs
// Each test function maps 1:1 to a Rust #[test] case.
// ============================================================================

func TestEachScenarioHasAMatchingRecipe(t *testing.T) {
	// Rust: each_scenario_has_a_matching_recipe
	scenarios := AllFailureScenarios()
	for _, scenario := range scenarios {
		recipe := RecipeFor(scenario)
		if recipe.Scenario != scenario {
			t.Errorf("recipe scenario %v should match requested scenario %v", recipe.Scenario, scenario)
		}
		if len(recipe.Steps) == 0 {
			t.Errorf("recipe for %s should have at least one step", scenario.String())
		}
		if recipe.MaxAttempts < 1 {
			t.Errorf("recipe for %s should allow at least one attempt", scenario.String())
		}
	}
}

// TestSuccessfulRecoveryReturnsRecoveredAndEmitsEvents verifies the behavior covered by
// successful recovery returns recovered and emits events.
func TestSuccessfulRecoveryReturnsRecoveredAndEmitsEvents(t *testing.T) {
	// Rust: successful_recovery_returns_recovered_and_emits_events
	ctx := NewRecoveryContext()
	scenario := TrustPromptUnresolved

	result := AttemptRecovery(scenario, ctx)

	if result.Type != "recovered" || result.StepsTaken == nil || *result.StepsTaken != 1 {
		t.Errorf("expected recovered with steps_taken=1, got %v", result)
	}
	if len(ctx.Events()) != 2 {
		t.Fatalf("expected 2 events, got %d", len(ctx.Events()))
	}

	// First event: RecoveryAttempted
	attempted := ctx.Events()[0]
	if attempted.Type != "recovery_attempted" || attempted.Scenario == nil || *attempted.Scenario != scenario {
		t.Errorf("first event should be RecoveryAttempted with correct scenario")
	}
	if attempted.Result == nil || attempted.Result.Type != "recovered" {
		t.Error("RecoveryAttempted result should be recovered")
	}

	// Second event: RecoverySucceeded
	if ctx.Events()[1].Type != "recovery_succeeded" {
		t.Errorf("second event should be recovery_succeeded, got %s", ctx.Events()[1].Type)
	}
}

// TestEscalationAfterMaxAttemptsExceeded verifies the behavior covered by escalation after max
// attempts exceeded.
func TestEscalationAfterMaxAttemptsExceeded(t *testing.T) {
	// Rust: escalation_after_max_attempts_exceeded
	ctx := NewRecoveryContext()
	scenario := PromptMisdelivery

	// First attempt succeeds
	first := AttemptRecovery(scenario, ctx)
	if first.Type != "recovered" {
		t.Errorf("first attempt should succeed, got %v", first)
	}

	// Second attempt should escalate
	second := AttemptRecovery(scenario, ctx)
	if second.Type != "escalation_required" || !strings.Contains(second.Reason, "max recovery attempts") {
		t.Errorf("second attempt should require escalation, got: %v", second)
	}

	// Verify attempt count is 1 (not incremented on escalation)
	if ctx.AttemptCount(scenario) != 1 {
		t.Errorf("expected attempt_count=1, got %d", ctx.AttemptCount(scenario))
	}

	// Should have an Escalated event
	foundEscalated := false
	for _, e := range ctx.Events() {
		if e.Type == "escalated" {
			foundEscalated = true
			break
		}
	}
	if !foundEscalated {
		t.Error("expected an Escalated event")
	}
}

// TestPartialRecoveryWhenStepFailsMidway verifies the behavior covered by partial recovery
// when step fails midway.
func TestPartialRecoveryWhenStepFailsMidway(t *testing.T) {
	// Rust: partial_recovery_when_step_fails_midway — PartialPluginStartup has two steps; fail at step 1
	ctx := NewRecoveryContext().WithFailAtStep(1)
	scenario := PartialPluginStartup

	result := AttemptRecovery(scenario, ctx)

	if result.Type != "partial_recovery" {
		t.Fatalf("expected partial_recovery, got %s", result.Type)
	}
	if len(result.Recovered) != 1 {
		t.Errorf("one step should have succeeded, got %d", len(result.Recovered))
	}
	if len(result.Remaining) != 1 {
		t.Errorf("one step should remain, got %d", len(result.Remaining))
	}

	// First recovered step should be RestartPlugin
	if result.Recovered[0].Type != "restart_plugin" {
		t.Errorf("first recovered step should be restart_plugin, got %s", result.Recovered[0].Type)
	}
	// Remaining step should be RetryMcpHandshake
	if result.Remaining[0].Type != "retry_mcp_handshake" {
		t.Errorf("remaining step should be retry_mcp_handshake, got %s", result.Remaining[0].Type)
	}

	// Should have a RecoveryFailed event
	foundFailed := false
	for _, e := range ctx.Events() {
		if e.Type == "recovery_failed" {
			foundFailed = true
			break
		}
	}
	if !foundFailed {
		t.Error("expected a RecoveryFailed event")
	}
}

// TestFirstStepFailureEscalatesImmediately verifies the behavior covered by first step failure
// escalates immediately.
func TestFirstStepFailureEscalatesImmediately(t *testing.T) {
	// Rust: first_step_failure_escalates_immediately — fail at step index 0
	ctx := NewRecoveryContext().WithFailAtStep(0)
	scenario := CompileRedCrossCrate

	result := AttemptRecovery(scenario, ctx)

	if result.Type != "escalation_required" || !strings.Contains(result.Reason, "failed at first step") {
		t.Errorf("zero-step failure should escalate, got: %v", result)
	}

	foundEscalated := false
	for _, e := range ctx.Events() {
		if e.Type == "escalated" {
			foundEscalated = true
			break
		}
	}
	if !foundEscalated {
		t.Error("expected an Escalated event")
	}
}

// TestEmittedEventsIncludeStructuredAttemptData verifies the behavior covered by emitted
// events include structured attempt data.
func TestEmittedEventsIncludeStructuredAttemptData(t *testing.T) {
	// Rust: emitted_events_include_structured_attempt_data
	ctx := NewRecoveryContext()
	scenario := McpHandshakeFailure

	_ = AttemptRecovery(scenario, ctx)

	// Find RecoveryAttempted event
	var attempted *RecoveryEvent
	for _, e := range ctx.Events() {
		if e.Type == "recovery_attempted" {
			attempted = &e
			break
		}
	}
	if attempted == nil || attempted.Scenario == nil || *attempted.Scenario != scenario {
		t.Fatal("should have emitted RecoveryAttempted event with correct scenario")
	}
	if attempted.Recipe == nil || len(attempted.Recipe.Steps) == 0 {
		t.Error("RecoveryAttempted should include recipe with steps")
	}
	if attempted.Result == nil || attempted.Result.Type != "recovered" {
		t.Error("RecoveryAttempted result should be recovered")
	}

	// Verify JSON serialization includes scenario name
	jsonData, err := json.Marshal(ctx.Events()[0])
	if err != nil {
		t.Fatalf("should serialize to JSON: %v", err)
	}
	if !strings.Contains(string(jsonData), "mcp_handshake_failure") {
		t.Error("serialized event should contain scenario name")
	}
}

// TestRecoveryContextTracksAttemptsPerScenario verifies the behavior covered by recovery
// context tracks attempts per scenario.
func TestRecoveryContextTracksAttemptsPerScenario(t *testing.T) {
	// Rust: recovery_context_tracks_attempts_per_scenario
	ctx := NewRecoveryContext()

	if ctx.AttemptCount(StaleBranch) != 0 {
		t.Error("initial attempt count should be 0")
	}
	_ = AttemptRecovery(StaleBranch, ctx)

	if ctx.AttemptCount(StaleBranch) != 1 {
		t.Errorf("expected attempt_count=1 for StaleBranch, got %d", ctx.AttemptCount(StaleBranch))
	}
	// Different scenario should still be 0
	if ctx.AttemptCount(PromptMisdelivery) != 0 {
		t.Errorf("expected attempt_count=0 for PromptMisdelivery, got %d", ctx.AttemptCount(PromptMisdelivery))
	}
}

// TestStaleBranchRecipeHasRebaseThenCleanBuild verifies the behavior covered by stale branch
// recipe has rebase then clean build.
func TestStaleBranchRecipeHasRebaseThenCleanBuild(t *testing.T) {
	// Rust: stale_branch_recipe_has_rebase_then_clean_build
	recipe := RecipeFor(StaleBranch)

	if len(recipe.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(recipe.Steps))
	}
	if recipe.Steps[0].Type != "rebase_branch" {
		t.Errorf("first step should be rebase_branch, got %s", recipe.Steps[0].Type)
	}
	if recipe.Steps[1].Type != "clean_build" {
		t.Errorf("second step should be clean_build, got %s", recipe.Steps[1].Type)
	}
}

// TestPartialPluginStartupRecipeHasRestartThenHandshake verifies the behavior covered by
// partial plugin startup recipe has restart then handshake.
func TestPartialPluginStartupRecipeHasRestartThenHandshake(t *testing.T) {
	// Rust: partial_plugin_startup_recipe_has_restart_then_handshake
	recipe := RecipeFor(PartialPluginStartup)

	if len(recipe.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(recipe.Steps))
	}
	if recipe.Steps[0].Type != "restart_plugin" {
		t.Errorf("first step should be restart_plugin, got %s", recipe.Steps[0].Type)
	}
	if recipe.Steps[1].Type != "retry_mcp_handshake" {
		t.Errorf("second step should be retry_mcp_handshake, got %s", recipe.Steps[1].Type)
	}
	// Verify timeout on handshake step
	if recipe.Steps[1].Timeout == nil || *recipe.Steps[1].Timeout != 3000 {
		t.Errorf("handshake timeout should be 3000")
	}
	if recipe.EscalationPolicy != LogAndContinue {
		t.Errorf("escalation policy should be log_and_continue, got %s", recipe.EscalationPolicy.String())
	}
}

// TestFailureScenarioDisplayAllVariants verifies the behavior covered by failure scenario
// display all variants.
func TestFailureScenarioDisplayAllVariants(t *testing.T) {
	// Rust: failure_scenario_display_all_variants
	cases := []struct {
		scenario FailureScenario
		expected string
	}{
		{TrustPromptUnresolved, "trust_prompt_unresolved"},
		{PromptMisdelivery, "prompt_misdelivery"},
		{StaleBranch, "stale_branch"},
		{CompileRedCrossCrate, "compile_red_cross_crate"},
		{McpHandshakeFailure, "mcp_handshake_failure"},
		{PartialPluginStartup, "partial_plugin_startup"},
	}

	for _, c := range cases {
		got := c.scenario.String()
		if got != c.expected {
			t.Errorf("%v.String() = %q, want %q", c.scenario, got, c.expected)
		}
	}
}

// TestMultiStepSuccessReportsCorrectStepsTaken verifies the behavior covered by multi step
// success reports correct steps taken.
func TestMultiStepSuccessReportsCorrectStepsTaken(t *testing.T) {
	// Rust: multi_step_success_reports_correct_steps_taken — StaleBranch has 2 steps
	ctx := NewRecoveryContext()
	scenario := StaleBranch

	result := AttemptRecovery(scenario, ctx)

	if result.Type != "recovered" || result.StepsTaken == nil || *result.StepsTaken != 2 {
		t.Errorf("expected recovered with steps_taken=2, got %v", result)
	}
}

// TestMcpHandshakeRecipeUsesAbortEscalationPolicy verifies the behavior covered by mcp
// handshake recipe uses abort escalation policy.
func TestMcpHandshakeRecipeUsesAbortEscalationPolicy(t *testing.T) {
	// Rust: mcp_handshake_recipe_uses_abort_escalation_policy
	recipe := RecipeFor(McpHandshakeFailure)

	if recipe.EscalationPolicy != Abort {
		t.Errorf("expected abort policy, got %s", recipe.EscalationPolicy.String())
	}
	if recipe.MaxAttempts != 1 {
		t.Errorf("expected max_attempts=1, got %d", recipe.MaxAttempts)
	}
}

// TestProviderFailureRecipeUsesRestartWorkerStep verifies the behavior covered by provider
// failure recipe uses restart worker step.
func TestProviderFailureRecipeUsesRestartWorkerStep(t *testing.T) {
	// Rust: provider_failure_recipe_uses_restart_worker_step
	recipe := RecipeFor(ProviderFailure)

	if recipe.Scenario != ProviderFailure {
		t.Errorf("expected ProviderFailure scenario")
	}
	found := false
	for _, step := range recipe.Steps {
		if step.Type == "restart_worker" {
			found = true
			break
		}
	}
	if !found {
		t.Error("recipe should contain restart_worker step")
	}
	if recipe.EscalationPolicy != AlertHuman {
		t.Errorf("expected alert_human policy, got %s", recipe.EscalationPolicy.String())
	}
	if recipe.MaxAttempts != 1 {
		t.Errorf("expected max_attempts=1, got %d", recipe.MaxAttempts)
	}
}

// TestProviderFailureRecoveryAttemptSucceedsThenEscalates verifies the behavior covered by
// provider failure recovery attempt succeeds then escalates.
func TestProviderFailureRecoveryAttemptSucceedsThenEscalates(t *testing.T) {
	// Rust: provider_failure_recovery_attempt_succeeds_then_escalates
	ctx := NewRecoveryContext()
	scenario := ProviderFailure

	// First attempt succeeds
	first := AttemptRecovery(scenario, ctx)
	if first.Type != "recovered" {
		t.Errorf("first attempt should succeed, got %v", first)
	}

	// Second attempt should escalate (max_attempts=1)
	second := AttemptRecovery(scenario, ctx)
	if second.Type != "escalation_required" {
		t.Errorf("second attempt should escalate, got %v", second)
	}

	foundEscalated := false
	for _, e := range ctx.Events() {
		if e.Type == "escalated" {
			foundEscalated = true
			break
		}
	}
	if !foundEscalated {
		t.Error("expected an Escalated event")
	}
}
