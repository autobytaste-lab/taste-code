package registry

import (
	"fmt"
	"sync"
	"time"
)

// TaskStatus represents the lifecycle state of a task.
type TaskStatus string

const (
	TaskCreated  TaskStatus = "created"
	TaskRunning  TaskStatus = "running"
	TaskCompleted TaskStatus = "completed"
	TaskFailed   TaskStatus = "failed"
	TaskStopped  TaskStatus = "stopped"
)

// String returns the snake_case representation of the status.
func (s TaskStatus) String() string {
	return string(s)
}

// TerminalStates returns true if this is a terminal task state.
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
	TaskID      string         `json:"task_id"`
	Prompt      string         `json:"prompt"`
	Description *string        `json:"description,omitempty"`
	Status      TaskStatus     `json:"status"`
	CreatedAt   int64          `json:"created_at"` // Unix epoch seconds
	UpdatedAt   int64          `json:"updated_at"` // Unix epoch seconds
	Messages    []TaskMessage  `json:"messages"`
	Output      string         `json:"output"`
	TeamID      *string        `json:"team_id,omitempty"`
}

// Max task messages retained per task. Older messages are evicted first.
const maxTaskMessages = 512

// Max output bytes retained per task before oldest content is evicted (1 MiB).
const maxTaskOutputBytes = 1048576

func nowUnix() int64 {
	return time.Now().Unix()
}

// TaskRegistry manages sub-agent task lifecycle in memory.
type TaskRegistry struct {
	mu      sync.Mutex
	tasks   map[string]*Task
	counter uint64
}

// NewTaskRegistry creates a new empty task registry.
func NewTaskRegistry() *TaskRegistry {
	return &TaskRegistry{
		tasks: make(map[string]*Task),
	}
}

// Create creates a new task with the given prompt and optional description.
func (r *TaskRegistry) Create(prompt, description string) *Task {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.createTaskInternal(prompt, &description, nil)
}

// CreateFromPacket creates a task from a TaskPacket-like scope.
// The description is derived from the scope path if available, otherwise from scope.
func (r *TaskRegistry) CreateFromPacket(objective, scopePath string) (*Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	desc := scopePath
	if desc == "" {
		return nil, fmt.Errorf("scope_path is required for packet-backed tasks")
	}

	return r.createTaskInternal(objective, &desc, nil), nil
}

func (r *TaskRegistry) createTaskInternal(prompt string, description *string, teamID *string) *Task {
	r.counter++
	ts := nowUnix()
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
	t.UpdatedAt = nowUnix()

	cp := *t
	cp.Messages = make([]TaskMessage, len(t.Messages))
	copy(cp.Messages, t.Messages)
	return &cp, nil
}

// Update appends a message to the task's conversation history. Returns an error if not found.
func (r *TaskRegistry) Update(taskID, message string) (*Task, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	t := r.tasks[taskID]
	if t == nil {
		return nil, fmt.Errorf("task not found: %s", taskID)
	}

	// Evict oldest messages when the cap is exceeded — keep most recent half.
	if len(t.Messages) >= maxTaskMessages {
		keep := maxTaskMessages / 2
		t.Messages = t.Messages[keep:]
	}

	ts := nowUnix()
	t.Messages = append(t.Messages, TaskMessage{
		Role:      "user",
		Content:   message,
		Timestamp: ts,
	})
	t.UpdatedAt = ts

	cp := *t
	cp.Messages = make([]TaskMessage, len(t.Messages))
	copy(cp.Messages, t.Messages)
	return &cp, nil
}

// Output returns the accumulated output for a task. Returns an error if not found.
func (r *TaskRegistry) Output(taskID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	t := r.tasks[taskID]
	if t == nil {
		return "", fmt.Errorf("task not found: %s", taskID)
	}
	return t.Output, nil
}

// AppendOutput appends text to a task's output buffer. Returns an error if not found.
func (r *TaskRegistry) AppendOutput(taskID, output string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	t := r.tasks[taskID]
	if t == nil {
		return fmt.Errorf("task not found: %s", taskID)
	}

	t.Output += output

	// Evict oldest output when the cap is exceeded — keep most recent half.
	if len(t.Output) > maxTaskOutputBytes {
		excess := len(t.Output) - maxTaskOutputBytes
		t.Output = t.Output[excess:]
	}

	t.UpdatedAt = nowUnix()
	return nil
}

// SetStatus changes a task's status. Returns an error if not found.
func (r *TaskRegistry) SetStatus(taskID string, status TaskStatus) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	t := r.tasks[taskID]
	if t == nil {
		return fmt.Errorf("task not found: %s", taskID)
	}

	t.Status = status
	t.UpdatedAt = nowUnix()
	return nil
}

// AssignTeam associates a team ID with a task. Returns an error if the task is not found.
func (r *TaskRegistry) AssignTeam(taskID, teamID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	t := r.tasks[taskID]
	if t == nil {
		return fmt.Errorf("task not found: %s", taskID)
	}

	t.TeamID = &teamID
	t.UpdatedAt = nowUnix()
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

// RemoveCompleted hard-deletes all completed and failed tasks, retaining only active ones.
// Returns the number of tasks removed.
func (r *TaskRegistry) RemoveCompleted() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	before := len(r.tasks)
	for id, t := range r.tasks {
		if t.Status == TaskCompleted || t.Status == TaskFailed {
			delete(r.tasks, id)
		}
	}
	return before - len(r.tasks)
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
