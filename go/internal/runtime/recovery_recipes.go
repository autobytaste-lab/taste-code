// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// FailureScenario / detectFailureScenario matches errors against known categories (context window exceeded, auth failure, network error, tool crash) and returns the appropriate recovery procedure for automatic remediation.
package runtime

import (
	"encoding/json"
	"fmt"
)

// FailureScenario represents one of the known failure categories with automatic recovery.
type FailureScenario int

const (
	TrustPromptUnresolved FailureScenario = iota
	PromptMisdelivery
	StaleBranch
	CompileRedCrossCrate
	McpHandshakeFailure
	PartialPluginStartup
	ProviderFailure
)

// FailureScenario.String returns the string representation used for display and logging.
func (s FailureScenario) String() string {
	switch s {
	case TrustPromptUnresolved:
		return "trust_prompt_unresolved"
	case PromptMisdelivery:
		return "prompt_misdelivery"
	case StaleBranch:
		return "stale_branch"
	case CompileRedCrossCrate:
		return "compile_red_cross_crate"
	case McpHandshakeFailure:
		return "mcp_handshake_failure"
	case PartialPluginStartup:
		return "partial_plugin_startup"
	case ProviderFailure:
		return "provider_failure"
	default:
		return fmt.Sprintf("failure_scenario(%d)", s)
	}
}

// AllFailureScenarios returns all known failure scenarios.
func AllFailureScenarios() []FailureScenario {
	return []FailureScenario{
		TrustPromptUnresolved,
		PromptMisdelivery,
		StaleBranch,
		CompileRedCrossCrate,
		McpHandshakeFailure,
		PartialPluginStartup,
		ProviderFailure,
	}
}

// FailureScenario.MarshalJSON marshals json for the FailureScenario receiver.
func (s FailureScenario) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.String())
}

// FailureScenario.UnmarshalJSON unmarshals json for the FailureScenario receiver.
func (s *FailureScenario) UnmarshalJSON(data []byte) error {
	var str string
	if err := json.Unmarshal(data, &str); err != nil {
		return err
	}
	switch str {
	case "trust_prompt_unresolved":
		*s = TrustPromptUnresolved
	case "prompt_misdelivery":
		*s = PromptMisdelivery
	case "stale_branch":
		*s = StaleBranch
	case "compile_red_cross_crate":
		*s = CompileRedCrossCrate
	case "mcp_handshake_failure":
		*s = McpHandshakeFailure
	case "partial_plugin_startup":
		*s = PartialPluginStartup
	case "provider_failure":
		*s = ProviderFailure
	default:
		return fmt.Errorf("unknown FailureScenario: %s", str)
	}
	return nil
}

// RecoveryStep is an individual step that can be executed as part of a recovery recipe.
type RecoveryStep struct {
	Type    string  `json:"type"`
	Timeout *uint64 `json:"timeout,omitempty"`
	Name    string  `json:"name,omitempty"`
}

// Predefined recovery steps matching the Rust enum variants.
var (
	AcceptTrustPrompt     = RecoveryStep{Type: "accept_trust_prompt"}
	RedirectPromptToAgent = RecoveryStep{Type: "redirect_prompt_to_agent"}
	RebaseBranch          = RecoveryStep{Type: "rebase_branch"}
	CleanBuild            = RecoveryStep{Type: "clean_build"}
	RestartWorker         = RecoveryStep{Type: "restart_worker"}
)

// RetryMcpHandshake creates a retry MCP handshake step with the given timeout.
func RetryMcpHandshake(timeout uint64) RecoveryStep {
	return RecoveryStep{Type: "retry_mcp_handshake", Timeout: &timeout}
}

// RestartPlugin creates a restart plugin step for the named plugin.
func RestartPlugin(name string) RecoveryStep {
	return RecoveryStep{Type: "restart_plugin", Name: name}
}

// EscalateToHuman creates an escalation step with a reason.
func EscalateToHuman(reason string) RecoveryStep {
	return RecoveryStep{Type: "escalate_to_human", Name: reason}
}

// RecoveryStep.StepType implements the step type operation for the RecoveryStep receiver.
func (s RecoveryStep) StepType() string {
	switch s.Type {
	case "accept_trust_prompt":
		return "AcceptTrustPrompt"
	case "redirect_prompt_to_agent":
		return "RedirectPromptToAgent"
	case "rebase_branch":
		return "RebaseBranch"
	case "clean_build":
		return "CleanBuild"
	case "retry_mcp_handshake":
		return "RetryMcpHandshake"
	case "restart_plugin":
		return "RestartPlugin"
	case "restart_worker":
		return "RestartWorker"
	case "escalate_to_human":
		return "EscalateToHuman"
	default:
		return s.Type
	}
}

// EscalationPolicy governs what happens when automatic recovery is exhausted.
type EscalationPolicy int

const (
	AlertHuman     EscalationPolicy = iota // AlertHuman
	LogAndContinue                         // LogAndContinue
	Abort                                  // Abort
)

// EscalationPolicy.String returns the string representation used for display and logging.
func (e EscalationPolicy) String() string {
	switch e {
	case AlertHuman:
		return "alert_human"
	case LogAndContinue:
		return "log_and_continue"
	case Abort:
		return "abort"
	default:
		return fmt.Sprintf("escalation_policy(%d)", e)
	}
}

// RecoveryRecipe encodes the sequence of steps to attempt for a given failure scenario.
type RecoveryRecipe struct {
	Scenario         FailureScenario  `json:"scenario"`
	Steps            []RecoveryStep   `json:"steps"`
	MaxAttempts      uint32           `json:"max_attempts"`
	EscalationPolicy EscalationPolicy `json:"escalation_policy"`
}

// RecoveryResult is the outcome of a recovery attempt.
type RecoveryResult struct {
	Type       string         `json:"type"`
	StepsTaken *uint32        `json:"steps_taken,omitempty"`
	Recovered  []RecoveryStep `json:"recovered,omitempty"`
	Remaining  []RecoveryStep `json:"remaining,omitempty"`
	Reason     string         `json:"reason,omitempty"`
}

// Recovered implements the recovered operation.
func Recovered(stepsTaken uint32) RecoveryResult {
	return RecoveryResult{Type: "recovered", StepsTaken: &stepsTaken}
}

// PartialRecovery implements the partial recovery operation.
func PartialRecovery(recovered, remaining []RecoveryStep) RecoveryResult {
	return RecoveryResult{
		Type:      "partial_recovery",
		Recovered: recovered,
		Remaining: remaining,
	}
}

// EscalationRequired implements the escalation required operation.
func EscalationRequired(reason string) RecoveryResult {
	return RecoveryResult{Type: "escalation_required", Reason: reason}
}

// RecoveryEvent is a structured event emitted during recovery.
type RecoveryEvent struct {
	Type     string           `json:"type"`
	Scenario *FailureScenario `json:"scenario,omitempty"`
	Recipe   *RecoveryRecipe  `json:"recipe,omitempty"`
	Result   *RecoveryResult  `json:"result,omitempty"`
}

// RecoveryAttempted implements the recovery attempted operation.
func RecoveryAttempted(scenario FailureScenario, recipe RecoveryRecipe, result RecoveryResult) RecoveryEvent {
	return RecoveryEvent{
		Type:     "recovery_attempted",
		Scenario: &scenario,
		Recipe:   &recipe,
		Result:   &result,
	}
}

// RecoverySucceeded implements the recovery succeeded operation.
func RecoverySucceeded() RecoveryEvent {
	return RecoveryEvent{Type: "recovery_succeeded"}
}

// RecoveryFailed implements the recovery failed operation.
func RecoveryFailed() RecoveryEvent {
	return RecoveryEvent{Type: "recovery_failed"}
}

// Escalated implements the escalated operation.
func Escalated() RecoveryEvent {
	return RecoveryEvent{Type: "escalated"}
}

// RecoveryContext tracks recovery state and emits events.
type RecoveryContext struct {
	attempts   map[FailureScenario]uint32
	events     []RecoveryEvent
	failAtStep *int // step index at which simulated execution fails; nil = all succeed
}

// NewRecoveryContext constructs and returns recovery context.
func NewRecoveryContext() *RecoveryContext {
	return &RecoveryContext{
		attempts: make(map[FailureScenario]uint32),
		events:   make([]RecoveryEvent, 0),
	}
}

// WithFailAtStep configures a step index at which simulated execution fails.
func (c *RecoveryContext) WithFailAtStep(index int) *RecoveryContext {
	c.failAtStep = &index
	return c
}

// Events returns the structured event log populated during recovery.
func (c *RecoveryContext) Events() []RecoveryEvent {
	return c.events
}

// AttemptCount returns the number of recovery attempts made for a scenario.
func (c *RecoveryContext) AttemptCount(scenario FailureScenario) uint32 {
	return c.attempts[scenario]
}

// RecipeFor returns the known recovery recipe for the given failure scenario.
func RecipeFor(scenario FailureScenario) RecoveryRecipe {
	switch scenario {
	case TrustPromptUnresolved:
		return RecoveryRecipe{
			Scenario:         scenario,
			Steps:            []RecoveryStep{AcceptTrustPrompt},
			MaxAttempts:      1,
			EscalationPolicy: AlertHuman,
		}
	case PromptMisdelivery:
		return RecoveryRecipe{
			Scenario:         scenario,
			Steps:            []RecoveryStep{RedirectPromptToAgent},
			MaxAttempts:      1,
			EscalationPolicy: AlertHuman,
		}
	case StaleBranch:
		return RecoveryRecipe{
			Scenario:         scenario,
			Steps:            []RecoveryStep{RebaseBranch, CleanBuild},
			MaxAttempts:      1,
			EscalationPolicy: AlertHuman,
		}
	case CompileRedCrossCrate:
		return RecoveryRecipe{
			Scenario:         scenario,
			Steps:            []RecoveryStep{CleanBuild},
			MaxAttempts:      1,
			EscalationPolicy: AlertHuman,
		}
	case McpHandshakeFailure:
		return RecoveryRecipe{
			Scenario:         scenario,
			Steps:            []RecoveryStep{RetryMcpHandshake(5000)},
			MaxAttempts:      1,
			EscalationPolicy: Abort,
		}
	case PartialPluginStartup:
		return RecoveryRecipe{
			Scenario: scenario,
			Steps: []RecoveryStep{
				RestartPlugin("stalled"),
				RetryMcpHandshake(3000),
			},
			MaxAttempts:      1,
			EscalationPolicy: LogAndContinue,
		}
	case ProviderFailure:
		return RecoveryRecipe{
			Scenario:         scenario,
			Steps:            []RecoveryStep{RestartWorker},
			MaxAttempts:      1,
			EscalationPolicy: AlertHuman,
		}
	default:
		return RecoveryRecipe{Scenario: scenario, Steps: nil, MaxAttempts: 0}
	}
}

// AttemptRecovery attempts automatic recovery for the given failure scenario.
func AttemptRecovery(scenario FailureScenario, ctx *RecoveryContext) RecoveryResult {
	recipe := RecipeFor(scenario)
	attemptCount := ctx.attempts[scenario]

	// Enforce one automatic recovery attempt before escalation.
	if attemptCount >= recipe.MaxAttempts {
		reason := fmt.Sprintf("max recovery attempts (%d) exceeded for %s", recipe.MaxAttempts, scenario.String())
		result := EscalationRequired(reason)
		ctx.events = append(ctx.events,
			RecoveryAttempted(scenario, recipe, result),
			Escalated(),
		)
		return result
	}

	ctx.attempts[scenario]++

	// Execute steps, honoring the optional fail_at_step simulation.
	var executed []RecoveryStep
	failed := false

	for i, step := range recipe.Steps {
		if ctx.failAtStep != nil && *ctx.failAtStep == i {
			failed = true
			break
		}
		executed = append(executed, step)
	}

	var result RecoveryResult
	if failed {
		remaining := recipe.Steps[len(executed):]
		if len(executed) == 0 {
			result = EscalationRequired(fmt.Sprintf("recovery failed at first step for %s", scenario.String()))
		} else {
			result = PartialRecovery(executed, remaining)
		}
	} else {
		result = Recovered(uint32(len(recipe.Steps)))
	}

	// Emit the attempt as structured event data.
	ctx.events = append(ctx.events, RecoveryAttempted(scenario, recipe, result))

	switch result.Type {
	case "recovered":
		ctx.events = append(ctx.events, RecoverySucceeded())
	case "partial_recovery":
		ctx.events = append(ctx.events, RecoveryFailed())
	case "escalation_required":
		ctx.events = append(ctx.events, Escalated())
	}

	return result
}
