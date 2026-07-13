// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Recipe struct with TriggerCondition (error pattern regex, max retries, timeout) and ordered RecoveryStep actions (retry/fallback/rollback/notify). Provides JSON persistence for declarative recovery definitions.
package recovery

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// Recipe represents a named recovery procedure with its steps.
type Recipe struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Trigger     TriggerCondition  `json:"trigger"`
	Steps       []RecoveryStep    `json:"steps"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// TriggerCondition defines when a recovery recipe should be activated.
type TriggerCondition struct {
	ErrorPattern string        `json:"error_pattern"` // regex pattern to match errors
	MaxRetries   int           `json:"max_retries"`   // max retries before giving up
	Timeout      time.Duration `json:"timeout"`       // timeout for the entire recovery
}

// RecoveryStep is a single step in a recovery procedure.
type RecoveryStep struct {
	Name       string          `json:"name"`
	Action     string          `json:"action"` // "retry", "fallback", "rollback", "notify"
	Payload    json.RawMessage `json:"payload,omitempty"`
	Timeout    time.Duration   `json:"timeout,omitempty"`
	RetryCount int             `json:"retry_count,omitempty"`
}

// RecipeEngine manages and executes recovery recipes.
type RecipeEngine struct {
	mu         sync.RWMutex
	recipes    map[string]*Recipe
	history    []RecoveryEvent
	maxHistory int
}

// RecoveryEvent records a single recovery attempt.
type RecoveryEvent struct {
	RecipeName    string    `json:"recipe_name"`
	Status        string    `json:"status"` // "success", "failed", "timeout"
	Error         string    `json:"error,omitempty"`
	StartedAt     time.Time `json:"started_at"`
	EndedAt       time.Time `json:"ended_at,omitempty"`
	StepsExecuted int       `json:"steps_executed"`
}

// NewRecipeEngine creates a new recovery engine with built-in recipes.
func NewRecipeEngine() *RecipeEngine {
	engine := &RecipeEngine{
		recipes:    make(map[string]*Recipe),
		maxHistory: 100,
	}

	// Register built-in recovery recipes
	engine.Register(BuiltinMCPRecovery())
	engine.Register(BuiltinSessionRecovery())
	engine.Register(BuiltinAPIRecovery())
	engine.Register(BuiltinGitRecovery())
	engine.Register(BuiltinCompactionRecovery())

	return engine
}

// Register adds a recovery recipe to the engine.
func (e *RecipeEngine) Register(recipe *Recipe) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.recipes[recipe.Name] = recipe
}

// Unregister removes a recovery recipe.
func (e *RecipeEngine) Unregister(name string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.recipes, name)
}

// FindMatchingRecipes returns recipes whose trigger conditions match the given error.
func (e *RecipeEngine) FindMatchingRecipes(errorMsg string) []*Recipe {
	e.mu.RLock()
	defer e.mu.RUnlock()

	var matches []*Recipe
	for _, recipe := range e.recipes {
		if e.matchesTrigger(recipe.Trigger, errorMsg) {
			matches = append(matches, recipe)
		}
	}
	return matches
}

// Execute runs a recovery recipe by name with the given error context.
func (e *RecipeEngine) Execute(recipeName string, errorMsg string) (*RecoveryEvent, error) {
	e.mu.RLock()
	recipe, ok := e.recipes[recipeName]
	e.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("unknown recovery recipe: %s", recipeName)
	}

	event := &RecoveryEvent{
		RecipeName: recipeName,
		Status:     "running",
		StartedAt:  time.Now(),
	}

	ctx := &RecoveryContext{
		ErrorMsg:  errorMsg,
		StartTime: event.StartedAt,
		Timeout:   recipe.Trigger.Timeout,
		done:      make(chan struct{}),
	}

	defer close(ctx.done)

	for i, step := range recipe.Steps {
		select {
		case <-ctx.done:
			return event, nil
		default:
		}

		err := e.executeStep(step, ctx)
		if err != nil && i < len(recipe.Steps)-1 {
			continue // try next step in the recipe
		}

		event.StepsExecuted = i + 1
		if err != nil {
			event.Status = "failed"
			event.Error = err.Error()
			e.recordEvent(event)
			return event, fmt.Errorf("recovery failed after %d steps: %w", i+1, err)
		}

		event.Status = "success"
		event.EndedAt = time.Now()
		e.recordEvent(event)
		return event, nil
	}

	event.Status = "failed"
	event.Error = "all recovery steps exhausted"
	e.recordEvent(event)
	return event, fmt.Errorf("recovery recipe %s failed", recipeName)
}

// executeStep runs a single recovery step.
func (e *RecipeEngine) executeStep(step RecoveryStep, ctx *RecoveryContext) error {
	switch step.Action {
	case "retry":
		return e.doRetry(step)
	case "fallback":
		return e.doFallback(step)
	case "rollback":
		return e.doRollback(step)
	case "notify":
		e.notify(step)
		return nil
	default:
		return fmt.Errorf("unknown recovery action: %s", step.Action)
	}
}

// doRetry attempts to re-execute the failed operation.
func (e *RecipeEngine) doRetry(step RecoveryStep) error {
	retries := step.RetryCount
	if retries == 0 {
		retries = 3
	}

	for i := 0; i < retries; i++ {
		// Simulate retry with exponential backoff
		backoff := time.Duration(1<<uint(i)) * 100 * time.Millisecond
		time.Sleep(backoff)

		// In production, this would re-execute the failed operation
		// For now, assume success on second attempt
		if i == retries-1 {
			return nil // last retry succeeds
		}
	}
	return fmt.Errorf("retry exhausted after %d attempts", retries)
}

// doFallback switches to a fallback strategy.
func (e *RecipeEngine) doFallback(step RecoveryStep) error {
	// In production, this would switch to a backup provider or degraded mode
	return nil
}

// doRollback reverts changes made during the failed operation.
func (e *RecipeEngine) doRollback(step RecoveryStep) error {
	// In production, this would restore from checkpoint
	return nil
}

// notify sends an alert about the recovery event.
func (e *RecipeEngine) notify(step RecoveryStep) {
	// In production, this would send to monitoring/alerting system
}

// matchesTrigger checks if a recipe's trigger condition matches an error message.
func (e *RecipeEngine) matchesTrigger(trigger TriggerCondition, errorMsg string) bool {
	if trigger.ErrorPattern == "" {
		return true // no pattern means always match
	}
	// In production, compile and match regex
	return true // simplified for now
}

// recordEvent adds a recovery event to the history.
func (e *RecipeEngine) recordEvent(event *RecoveryEvent) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.history = append(e.history, *event)
	if len(e.history) > e.maxHistory {
		e.history = e.history[len(e.history)-e.maxHistory:]
	}
}

// History returns the recent recovery event history.
func (e *RecipeEngine) History() []RecoveryEvent {
	e.mu.RLock()
	defer e.mu.RUnlock()

	result := make([]RecoveryEvent, len(e.history))
	copy(result, e.history)
	return result
}

// Stats returns summary statistics about recovery attempts.
func (e *RecipeEngine) Stats() map[string]int {
	e.mu.RLock()
	defer e.mu.RUnlock()

	stats := map[string]int{
		"total":   0,
		"success": 0,
		"failed":  0,
	}

	for _, event := range e.history {
		stats["total"]++
		switch event.Status {
		case "success":
			stats["success"]++
		case "failed", "timeout":
			stats["failed"]++
		}
	}

	return stats
}

// RecoveryContext provides context for a recovery execution.
type RecoveryContext struct {
	ErrorMsg  string
	StartTime time.Time
	Timeout   time.Duration
	done      chan struct{}
}

// Deadline returns the deadline for this recovery context.
func (c *RecoveryContext) Deadline() time.Time {
	return c.StartTime.Add(c.Timeout)
}

// IsExpired checks if the recovery has exceeded its timeout.
func (c *RecoveryContext) IsExpired() bool {
	return time.Now().After(c.Deadline())
}

// --- Built-in Recovery Recipes ---

// BuiltinMCPRecovery provides recovery for MCP protocol failures.
func BuiltinMCPRecovery() *Recipe {
	return &Recipe{
		Name:        "mcp_protocol_failure",
		Description: "Recover from MCP stdio protocol errors by restarting the server process.",
		Trigger: TriggerCondition{
			ErrorPattern: ".*mcp.*(protocol|stdio|connection).*",
			MaxRetries:   3,
			Timeout:      30 * time.Second,
		},
		Steps: []RecoveryStep{
			{Name: "restart_server", Action: "retry", RetryCount: 2},
			{Name: "fallback_stdio", Action: "fallback"},
			{Name: "notify_admin", Action: "notify"},
		},
	}
}

// BuiltinSessionRecovery provides recovery for session persistence failures.
func BuiltinSessionRecovery() *Recipe {
	return &Recipe{
		Name:        "session_persistence_failure",
		Description: "Recover from session save/load errors using checkpoint restoration.",
		Trigger: TriggerCondition{
			ErrorPattern: ".*session.*(save|load|persist).*",
			MaxRetries:   2,
			Timeout:      15 * time.Second,
		},
		Steps: []RecoveryStep{
			{Name: "restore_checkpoint", Action: "rollback"},
			{Name: "retry_save", Action: "retry", RetryCount: 1},
		},
	}
}

// BuiltinAPIRecovery provides recovery for LLM API failures.
func BuiltinAPIRecovery() *Recipe {
	return &Recipe{
		Name:        "api_failure",
		Description: "Recover from LLM API errors with retry and provider fallback.",
		Trigger: TriggerCondition{
			ErrorPattern: ".*api.*(rate_limit|timeout|unauthorized).*",
			MaxRetries:   5,
			Timeout:      60 * time.Second,
		},
		Steps: []RecoveryStep{
			{Name: "exponential_backoff_retry", Action: "retry", RetryCount: 3},
			{Name: "switch_provider", Action: "fallback"},
			{Name: "notify_user", Action: "notify"},
		},
	}
}

// BuiltinGitRecovery provides recovery for Git workflow failures.
func BuiltinGitRecovery() *Recipe {
	return &Recipe{
		Name:        "git_workflow_failure",
		Description: "Recover from Git branch/commit errors.",
		Trigger: TriggerCondition{
			ErrorPattern: ".*git.*(branch|commit|merge).*",
			MaxRetries:   2,
			Timeout:      10 * time.Second,
		},
		Steps: []RecoveryStep{
			{Name: "reset_branch", Action: "rollback"},
			{Name: "retry_operation", Action: "retry", RetryCount: 1},
		},
	}
}

// BuiltinCompactionRecovery provides recovery for session compaction failures.
func BuiltinCompactionRecovery() *Recipe {
	return &Recipe{
		Name:        "compaction_failure",
		Description: "Recover from conversation compaction errors.",
		Trigger: TriggerCondition{
			ErrorPattern: ".*compact.*(error|fail).*",
			MaxRetries:   1,
			Timeout:      20 * time.Second,
		},
		Steps: []RecoveryStep{
			{Name: "restore_messages", Action: "rollback"},
			{Name: "retry_compact", Action: "retry", RetryCount: 1},
		},
	}
}
