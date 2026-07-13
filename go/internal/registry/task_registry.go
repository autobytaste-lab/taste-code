// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// TaskStatus enum (Created/Running/Completed/Failed/Stopped) and TaskRegistry for create/update/delete/evict operations on background tasks with lifecycle state tracking.
package registry

import (
	"fmt"
	"sync"
	"time"
)

// TaskStatus represents the lifecycle state of a task.
type TaskStatus string

const (
	TaskCreated   TaskStatus = "created"
	TaskRunning   TaskStatus = "running"
	TaskCompleted TaskStatus = "completed"
	TaskFailed    TaskStatus = "failed"
	TaskStopped   TaskStatus = "stopped"
)

// String returns the snake_case representation of the status.
func (s TaskStatus) String() string {
	return string(s)
}

// IsTerminal returns true if this is a terminal task state.
func (s TaskStatus) IsTerminal() bool {
	switch s {
	case TaskCompleted, TaskFailed, TaskStopped:
		return true
	default:
		return false
	}
}

// TaskMessage represents a single message in a task's conversation history.
type TaskMessage struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	Timestamp int64  `json:"timestamp"` // Unix epoch seconds
}

// Task represents a sub-agent task managed by the registry.
type Task struct {
	TaskID      string                 `json:"task_id"`
	Prompt      string                 `json:"prompt"`
	Description *string                `json:"description,omitempty"`
	Status      TaskStatus             `json:"status"`
	CreatedAt   int64                  `json:"created_at"` // Unix epoch seconds
	UpdatedAt   int64                  `json:"updated_at"` // Unix epoch seconds
	Messages    []TaskMessage          `json:"messages"`
	Output      string                 `json:"output"`
	TeamID      *string                `json:"team_id,omitempty"`
	Route       map[string]interface{} `json:"route,omitempty"`
}

// EvictionPolicy controls how stale or terminal-state entries are cleaned up
// from in-memory registries to prevent unbounded memory growth.
type EvictionPolicy struct {
	MaxEntries         *int64 // Maximum number of entries before a forced sweep is triggered.
	StaleTTLSeconds    *int64 // Seconds after which a stale entry (e.g. disconnected server) is evicted.
	AutoRemoveTerminal bool   // Whether to automatically remove terminal-state tasks/teams/crons.
}

// DefaultEvictionPolicy returns the default eviction policy configuration.
func DefaultEvictionPolicy() EvictionPolicy {
	staleTTL := int64(1800) // 30 minutes
	return EvictionPolicy{
		MaxEntries:         nil,
		StaleTTLSeconds:    &staleTTL,
		AutoRemoveTerminal: false,
	}
}

// NewEvictionPolicy creates a new eviction policy with default values.
func NewEvictionPolicy() EvictionPolicy {
	return DefaultEvictionPolicy()
}

// WithMaxEntries sets the maximum number of entries before a forced sweep.
func (p EvictionPolicy) WithMaxEntries(max int64) EvictionPolicy {
	p.MaxEntries = &max
	return p
}

// WithStaleTTLSeconds sets the stale TTL in seconds.
func (p EvictionPolicy) WithStaleTTLSeconds(secs int64) EvictionPolicy {
	p.StaleTTLSeconds = &secs
	return p
}

// WithAutoRemoveTerminal enables automatic removal of terminal-state entries.
func (p EvictionPolicy) WithAutoRemoveTerminal(enabled bool) EvictionPolicy {
	p.AutoRemoveTerminal = enabled
	return p
}

// ShouldSweep checks whether a forced sweep should be triggered based on entry count.
func (p EvictionPolicy) ShouldSweep(currentLen int64) bool {
	if p.MaxEntries != nil && currentLen >= *p.MaxEntries {
		return true
	}
	return false
}

// IsStale checks whether an entry with the given last-updated timestamp is stale.
func (p EvictionPolicy) IsStale(lastUpdated int64) bool {
	if p.StaleTTLSeconds == nil || *p.StaleTTLSeconds <= 0 {
		return false
	}
	elapsed := time.Now().Unix() - lastUpdated
	return elapsed >= *p.StaleTTLSeconds
}

// TaskRegistry manages sub-agent task lifecycle in memory.
type TaskRegistry struct {
	policy  EvictionPolicy
	mu      sync.Mutex
	tasks   map[string]*Task
	counter uint64
}

// NewTaskRegistry creates a new empty task registry with default eviction policy.
func NewTaskRegistry() *TaskRegistry {
	return &TaskRegistry{
		policy: DefaultEvictionPolicy(),
		tasks:  make(map[string]*Task),
	}
}

// SetPolicy updates the eviction policy for this registry.
func (r *TaskRegistry) SetPolicy(policy EvictionPolicy) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.policy = policy
}

// GetPolicy returns a copy of the current eviction policy.
func (r *TaskRegistry) GetPolicy() EvictionPolicy {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.policy
}

// Create creates a new task with the given prompt and optional description.
func (r *TaskRegistry) Create(prompt, description string) *Task {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.createInternal(prompt, &description, nil)
}

// CreateFromPacket creates a task from a TaskPacket-like scope.
func (r *TaskRegistry) CreateFromPacket(objective, scopePath string) (*Task, error) {
	return r.CreateFromPacketWithRoute(objective, scopePath, nil)
}

// CreateFromPacketWithRoute creates a task from a TaskPacket-like scope and persists optional route metadata.
func (r *TaskRegistry) CreateFromPacketWithRoute(objective, scopePath string, route map[string]interface{}) (*Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if scopePath == "" {
		return nil, fmt.Errorf("scope_path is required for packet-backed tasks")
	}

	task := r.createInternal(objective, &scopePath, nil)
	task.Route = copyTaskRoute(route)
	return task, nil
}

// TaskRegistry.createInternal implements the create internal operation for the TaskRegistry receiver.
func (r *TaskRegistry) createInternal(prompt string, description *string, teamID *string) *Task {
	r.counter++
	ts := time.Now().Unix()
	taskID := fmt.Sprintf("task_%08x_%d", ts, r.counter)

	task := &Task{
		TaskID:      taskID,
		Prompt:      prompt,
		Description: description,
		Status:      TaskCreated,
		CreatedAt:   ts,
		UpdatedAt:   ts,
		Messages:    make([]TaskMessage, 0),
		Output:      "",
		TeamID:      teamID,
	}

	r.tasks[taskID] = task
	return task
}

// copyTaskRoute implements the copy task route operation.
func copyTaskRoute(route map[string]interface{}) map[string]interface{} {
	if len(route) == 0 {
		return nil
	}
	out := make(map[string]interface{}, len(route))
	for key, value := range route {
		out[key] = value
	}
	return out
}

// Get retrieves a task by ID. Returns nil if not found.
func (r *TaskRegistry) Get(taskID string) *Task {
	r.mu.Lock()
	defer r.mu.Unlock()

	t := r.tasks[taskID]
	if t == nil {
		return nil
	}
	cp := *t
	cp.Messages = make([]TaskMessage, len(t.Messages))
	copy(cp.Messages, t.Messages)
	cp.Route = copyTaskRoute(t.Route)
	return &cp
}

// List returns all tasks, optionally filtered by status.
func (r *TaskRegistry) List(statusFilter *TaskStatus) []*Task {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := make([]*Task, 0, len(r.tasks))
	for _, t := range r.tasks {
		if statusFilter != nil && t.Status != *statusFilter {
			continue
		}
		cp := *t
		cp.Messages = make([]TaskMessage, len(t.Messages))
		copy(cp.Messages, t.Messages)
		cp.Route = copyTaskRoute(t.Route)
		result = append(result, &cp)
	}
	return result
}

// Stop transitions a task to the Stopped state. Returns an error if the task
// is not found or already in a terminal state.
func (r *TaskRegistry) Stop(taskID string) (*Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	t := r.tasks[taskID]
	if t == nil {
		return nil, fmt.Errorf("task not found: %s", taskID)
	}

	if t.Status.IsTerminal() {
		return nil, fmt.Errorf("task %s is already in terminal state: %s", taskID, t.Status)
	}

	t.Status = TaskStopped
	t.UpdatedAt = time.Now().Unix()

	cp := *t
	cp.Messages = make([]TaskMessage, len(t.Messages))
	copy(cp.Messages, t.Messages)
	cp.Route = copyTaskRoute(t.Route)
	return &cp, nil
}

// Update appends a message to the task's conversation history.
func (r *TaskRegistry) Update(taskID, message string) (*Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	t := r.tasks[taskID]
	if t == nil {
		return nil, fmt.Errorf("task not found: %s", taskID)
	}

	// Evict oldest messages when the cap is exceeded.
	const maxTaskMessages = 512
	if len(t.Messages) >= maxTaskMessages {
		keep := maxTaskMessages / 2
		t.Messages = t.Messages[keep:]
	}

	ts := time.Now().Unix()
	t.Messages = append(t.Messages, TaskMessage{
		Role:      "user",
		Content:   message,
		Timestamp: ts,
	})
	t.UpdatedAt = ts

	cp := *t
	cp.Messages = make([]TaskMessage, len(t.Messages))
	copy(cp.Messages, t.Messages)
	cp.Route = copyTaskRoute(t.Route)
	return &cp, nil
}

// Output returns the accumulated output for a task.
func (r *TaskRegistry) Output(taskID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	t := r.tasks[taskID]
	if t == nil {
		return "", fmt.Errorf("task not found: %s", taskID)
	}
	return t.Output, nil
}

// AppendOutput appends text to a task's output buffer.
func (r *TaskRegistry) AppendOutput(taskID, output string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	t := r.tasks[taskID]
	if t == nil {
		return fmt.Errorf("task not found: %s", taskID)
	}

	const maxTaskOutputBytes = 1048576 // 1 MiB
	t.Output += output

	// Evict oldest output when the cap is exceeded.
	if len(t.Output) > maxTaskOutputBytes {
		excess := len(t.Output) - maxTaskOutputBytes
		t.Output = t.Output[excess:]
	}

	t.UpdatedAt = time.Now().Unix()
	return nil
}

// SetStatus changes a task's status.
func (r *TaskRegistry) SetStatus(taskID string, status TaskStatus) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	t := r.tasks[taskID]
	if t == nil {
		return fmt.Errorf("task not found: %s", taskID)
	}

	t.Status = status
	t.UpdatedAt = time.Now().Unix()
	return nil
}

// AssignTeam associates a team ID with a task.
func (r *TaskRegistry) AssignTeam(taskID, teamID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	t := r.tasks[taskID]
	if t == nil {
		return fmt.Errorf("task not found: %s", taskID)
	}

	t.TeamID = &teamID
	t.UpdatedAt = time.Now().Unix()
	return nil
}

// Remove deletes a task by ID. Returns true if the task was found and removed.
func (r *TaskRegistry) Remove(taskID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.tasks[taskID]; !ok {
		return false
	}

	delete(r.tasks, taskID)
	return true
}

// EvictStale removes all tasks that have been idle longer than the stale TTL.
// Returns the number of tasks removed.
func (r *TaskRegistry) EvictStale() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.policy.StaleTTLSeconds == nil || *r.policy.StaleTTLSeconds <= 0 {
		return 0
	}

	now := time.Now().Unix()
	removed := 0
	for id, t := range r.tasks {
		elapsed := now - t.UpdatedAt
		if elapsed >= *r.policy.StaleTTLSeconds {
			delete(r.tasks, id)
			removed++
		}
	}
	return removed
}

// EvictTerminal removes all tasks that are in a terminal state.
// Only runs when auto_remove_terminal is enabled in the policy.
// Returns the number of tasks removed.
func (r *TaskRegistry) EvictTerminal() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.policy.AutoRemoveTerminal {
		return 0
	}

	removed := 0
	for id, t := range r.tasks {
		if t.Status.IsTerminal() {
			delete(r.tasks, id)
			removed++
		}
	}
	return removed
}

// Sweep removes tasks based on the eviction policy: stale TTL and terminal state.
// Also enforces max entries if configured. Returns the number of tasks removed.
func (r *TaskRegistry) Sweep() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	total := 0

	// Remove stale entries first.
	if r.policy.StaleTTLSeconds != nil && *r.policy.StaleTTLSeconds > 0 {
		now := time.Now().Unix()
		for id, t := range r.tasks {
			elapsed := now - t.UpdatedAt
			if elapsed >= *r.policy.StaleTTLSeconds {
				delete(r.tasks, id)
				total++
			}
		}
	}

	// Remove terminal entries if enabled.
	if r.policy.AutoRemoveTerminal {
		for id, t := range r.tasks {
			if t.Status.IsTerminal() {
				delete(r.tasks, id)
				total++
			}
		}
	}

	// Enforce max entries — remove oldest tasks by updated_at.
	if r.policy.MaxEntries != nil && int64(len(r.tasks)) > *r.policy.MaxEntries {
		// Collect all tasks and sort by updated_at ascending to evict oldest first.
		tasks := make([]*Task, 0, len(r.tasks))
		for _, t := range r.tasks {
			tasks = append(tasks, t)
		}
		// Simple selection: find the task with the oldest updated_at and remove it.
		for int64(len(r.tasks)) > *r.policy.MaxEntries {
			oldestID := ""
			oldestTime := int64(0)
			for id, t := range r.tasks {
				if oldestID == "" || t.UpdatedAt < oldestTime {
					oldestID = id
					oldestTime = t.UpdatedAt
				}
			}
			if oldestID != "" {
				delete(r.tasks, oldestID)
				total++
			} else {
				break
			}
		}
	}

	return total
}

// Len returns the number of tasks in the registry.
func (r *TaskRegistry) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.tasks)
}

// IsEmpty returns true if the registry contains no tasks.
func (r *TaskRegistry) IsEmpty() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.tasks) == 0
}
