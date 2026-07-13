// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// FailureScenario, RecoveryStep, EscalationPolicy: declarative recovery procedures for known failure modes (network timeout, context window exceeded, auth failure) with max retries and notification channels.
package policy

import (
	"fmt"
	"strings"
	"time"
)

// FailureScenario describes a known failure mode that can be recovered from.
type FailureScenario struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Steps       []RecoveryStep    `json:"steps"`
	Escalation  *EscalationPolicy `json:"escalation,omitempty"`
}

// RecoveryStep is a single action in a recovery procedure.
type RecoveryStep struct {
	Action    string            `json:"action"` // e.g., "restart", "rollback", "notify"
	Target    string            `json:"target"` // what to act on (server, session, lane)
	Payload   map[string]string `json:"payload,omitempty"`
	Condition *string           `json:"condition,omitempty"` // optional condition to check before executing
}

// EscalationPolicy defines when and how to escalate a recovery failure.
type EscalationPolicy struct {
	MaxRetries     int      `json:"max_retries"`
	RetryDelaySecs int      `json:"retry_delay_secs"`
	EscalateTo     string   `json:"escalate_to"` // "human", "manager", "none"
	NotifyChannels []string `json:"notify_channels,omitempty"`
}

// RecoveryRecipe defines a complete recovery procedure for a specific failure.
type RecoveryRecipe struct {
	ID              string          `json:"id"`
	FailureScenario FailureScenario `json:"failure_scenario"`
	CreatedAt       int64           `json:"created_at"`
	LastExecuted    *int64          `json:"last_executed,omitempty"`
	ExecutionCount  int             `json:"execution_count"`
}

// RecipeManager manages recovery recipes and their execution.
type RecipeManager struct {
	recipes map[string]*RecoveryRecipe
}

// NewRecipeManager creates a new recipe manager.
func NewRecipeManager() *RecipeManager {
	return &RecipeManager{
		recipes: make(map[string]*RecoveryRecipe),
	}
}

// Register adds a recovery recipe to the manager.
func (m *RecipeManager) Register(recipe *RecoveryRecipe) error {
	if recipe.ID == "" || recipe.FailureScenario.Name == "" {
		return fmt.Errorf("recipe ID and scenario name are required")
	}

	m.recipes[recipe.ID] = recipe
	return nil
}

// Get retrieves a recovery recipe by ID.
func (m *RecipeManager) Get(id string) (*RecoveryRecipe, error) {
	recipe, ok := m.recipes[id]
	if !ok {
		return nil, fmt.Errorf("recovery recipe %s not found", id)
	}
	return recipe, nil
}

// List returns all registered recovery recipes.
func (m *RecipeManager) List() []*RecoveryRecipe {
	result := make([]*RecoveryRecipe, 0, len(m.recipes))
	for _, r := range m.recipes {
		result = append(result, r)
	}
	return result
}

// Execute runs a recovery recipe for the given failure.
func (m *RecipeManager) Execute(recipeID string, failureContext map[string]string) (*RecoveryResult, error) {
	recipe, ok := m.recipes[recipeID]
	if !ok {
		return nil, fmt.Errorf("recovery recipe %s not found", recipeID)
	}

	result := &RecoveryResult{
		RecipeID:      recipeID,
		Status:        StatusRunning,
		StartedAt:     nowUnix(),
		StepsExecuted: make([]StepResult, 0),
		Context:       failureContext,
	}

	for i, step := range recipe.FailureScenario.Steps {
		stepResult := m.executeStep(step, failureContext)
		result.StepsExecuted = append(result.StepsExecuted, stepResult)

		if !stepResult.Success {
			// Check if we should retry or escalate
			if recipe.FailureScenario.Escalation != nil && i < recipe.FailureScenario.Escalation.MaxRetries-1 {
				stepResult.Retry = true
				result.Status = StatusRetryable
				continue
			}

			result.Status = StatusFailed
			return result, fmt.Errorf("recovery step %d failed: %s", i+1, step.Action)
		}
	}

	result.Status = StatusCompleted
	if recipe.FailureScenario.Escalation != nil {
		esc := *recipe.FailureScenario.Escalation
		result.EscalationPolicy = &esc
	}

	// Update recipe metadata
	now := nowUnix()
	recipe.LastExecuted = &now
	recipe.ExecutionCount++

	return result, nil
}

// executeStep executes a single recovery step.
func (m *RecipeManager) executeStep(step RecoveryStep, context map[string]string) StepResult {
	result := StepResult{
		Action:  step.Action,
		Target:  step.Target,
		Success: true,
	}

	// Check condition if present
	if step.Condition != nil && !m.checkCondition(*step.Condition, context) {
		result.Success = false
		result.ErrorMessage = fmt.Sprintf("condition not met: %s", *step.Condition)
		return result
	}

	switch step.Action {
	case "restart":
		result.ErrorMessage = fmt.Sprintf("restarting %s (simulated)", step.Target)
	case "rollback":
		result.ErrorMessage = fmt.Sprintf("rolling back %s (simulated)", step.Target)
	case "notify":
		result.ErrorMessage = fmt.Sprintf("notifying about %s failure", step.Target)
	case "cleanup":
		result.ErrorMessage = fmt.Sprintf("cleaning up %s resources", step.Target)
	default:
		result.Success = false
		result.ErrorMessage = fmt.Sprintf("unknown action: %s", step.Action)
	}

	return result
}

// checkCondition evaluates a simple condition string against context.
func (m *RecipeManager) checkCondition(condition string, context map[string]string) bool {
	condition = strings.TrimSpace(condition)

	if condition == "true" || condition == "" {
		return true
	}

	parts := strings.SplitN(condition, "=", 2)
	if len(parts) != 2 {
		return false
	}

	key := strings.TrimSpace(parts[0])
	expected := strings.TrimSpace(parts[1])

	actual, ok := context[key]
	if !ok {
		return false
	}

	return actual == expected
}

// RecoveryResult holds the outcome of a recovery recipe execution.
type RecoveryResult struct {
	RecipeID         string            `json:"recipe_id"`
	Status           RecoveryStatus    `json:"status"`
	StartedAt        int64             `json:"started_at"`
	EndedAt          *int64            `json:"ended_at,omitempty"`
	StepsExecuted    []StepResult      `json:"steps_executed"`
	Context          map[string]string `json:"context"`
	EscalationPolicy *EscalationPolicy `json:"escalation_policy,omitempty"`
}

// StepResult holds the outcome of a single recovery step.
type StepResult struct {
	Action       string `json:"action"`
	Target       string `json:"target"`
	Success      bool   `json:"success"`
	Retry        bool   `json:"retry,omitempty"`
	Message      string `json:"message,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
}

// RecoveryStatus indicates the outcome of a recovery execution.
type RecoveryStatus string

const (
	StatusRunning   RecoveryStatus = "running"
	StatusCompleted RecoveryStatus = "completed"
	StatusFailed    RecoveryStatus = "failed"
	StatusRetryable RecoveryStatus = "retryable"
)

// nowUnix implements the now unix operation.
func nowUnix() int64 {
	return time.Now().Unix()
}
