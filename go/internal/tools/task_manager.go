// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// TaskPacket / TaskStatus enums create, track, and persist structured background tasks with acceptance tests, branch/commit policies, scope definition, and reporting contract for worker dispatch.
package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// TaskStatus represents the current state of a task.
type TaskStatus string

const (
	TaskPending   TaskStatus = "pending"
	TaskRunning   TaskStatus = "running"
	TaskCompleted TaskStatus = "completed"
	TaskFailed    TaskStatus = "failed"
)

// TaskPacket defines a structured task specification.
type TaskPacket struct {
	AcceptanceTests   []string          // Test cases the task must pass
	BranchPolicy      string            // Branch naming/creation policy
	CommitPolicy      string            // Commit message/formatting policy
	EscalationPolicy  string            // When/how to escalate issues
	Objective         string            // High-level goal description
	Repo              string            // Repository path or URL
	Scope             string            // What the task should accomplish
	ReportingContract map[string]string // Key-value reporting requirements
	Responsibility    string            // Optional model routing responsibility
	Privacy           string            // Optional model routing privacy hint
	ModelEntryID      string            // Selected model registry entry
	Provider          string            // Selected provider name
	Model             string            // Selected model name
	BaseURL           string            // Selected provider base URL
	FallbackChain     []string          // Ordered fallback model entry IDs
}

// TaskInfo holds metadata about a managed task.
type TaskInfo struct {
	ID              string     `json:"id"`
	Objective       string     `json:"objective"`
	Status          TaskStatus `json:"status"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	AcceptanceTests []string   `json:"acceptance_tests,omitempty"`
}

// Manager handles task lifecycle and persistence.
type Manager struct {
	mu        sync.Mutex
	tasks     map[string]*TaskInfo
	storePath string
}

// NewManager creates a new task manager with the given store path.
func NewManager(storePath string) *Manager {
	return &Manager{
		tasks:     make(map[string]*TaskInfo),
		storePath: storePath,
	}
}

// CreateTask creates a new task from a TaskPacket and returns its ID.
func (m *Manager) CreateTask(packet TaskPacket) (string, error) {
	if err := validatePacket(&packet); err != nil {
		return "", fmt.Errorf("invalid task packet: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	id := generateID()
	task := &TaskInfo{
		ID:              id,
		Objective:       packet.Objective,
		Status:          TaskPending,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
		AcceptanceTests: packet.AcceptanceTests,
	}

	m.tasks[id] = task
	return id, m.saveLocked()
}

// GetTask retrieves a task by ID.
func (m *Manager) GetTask(id string) (*TaskInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	task, ok := m.tasks[id]
	if !ok {
		return nil, fmt.Errorf("task %s not found", id)
	}
	return cloneTaskInfo(task), nil
}

// UpdateStatus updates the status of a task.
func (m *Manager) UpdateStatus(id string, status TaskStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	task, ok := m.tasks[id]
	if !ok {
		return fmt.Errorf("task %s not found", id)
	}

	task.Status = status
	task.UpdatedAt = time.Now()
	return m.saveLocked()
}

// ListTasks returns all tasks.
func (m *Manager) ListTasks() ([]*TaskInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	result := make([]*TaskInfo, 0, len(m.tasks))
	for _, task := range m.tasks {
		result = append(result, cloneTaskInfo(task))
	}
	return result, nil
}

// DeleteTask removes a task by ID.
func (m *Manager) DeleteTask(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.tasks[id]; !ok {
		return fmt.Errorf("task %s not found", id)
	}

	delete(m.tasks, id)
	return m.saveLocked()
}

// LoadTasks loads persisted tasks from disk.
func (m *Manager) LoadTasks() error {
	if m.storePath == "" {
		return nil
	}
	data, err := os.ReadFile(m.storePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // No store file yet
		}
		return fmt.Errorf("read task store: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	var tasks []*TaskInfo
	if err := json.Unmarshal(data, &tasks); err != nil {
		return fmt.Errorf("parse task store: %w", err)
	}

	loaded := make(map[string]*TaskInfo, len(tasks))
	for _, t := range tasks {
		if t == nil || t.ID == "" {
			continue
		}
		loaded[t.ID] = cloneTaskInfo(t)
	}
	m.tasks = loaded
	return nil
}

// save persists the current task state to disk.
func (m *Manager) save() error {
	if m.storePath == "" {
		return nil
	}

	dir := filepath.Dir(m.storePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create store dir: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	return m.saveLocked()
}

// Manager.saveLocked implements the save locked operation for the Manager receiver.
func (m *Manager) saveLocked() error {
	if m.storePath == "" {
		return nil
	}

	dir := filepath.Dir(m.storePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create store dir: %w", err)
	}

	tasks := make([]*TaskInfo, 0, len(m.tasks))
	for _, t := range m.tasks {
		tasks = append(tasks, cloneTaskInfo(t))
	}

	data, err := json.MarshalIndent(tasks, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal tasks: %w", err)
	}

	return os.WriteFile(m.storePath, data, 0644)
}

// cloneTaskInfo implements the clone task info operation.
func cloneTaskInfo(task *TaskInfo) *TaskInfo {
	if task == nil {
		return nil
	}
	cp := *task
	cp.AcceptanceTests = append([]string(nil), task.AcceptanceTests...)
	return &cp
}

// validatePacket checks that a TaskPacket has required fields.
func validatePacket(packet *TaskPacket) error {
	if packet.Objective == "" {
		return fmt.Errorf("objective is required")
	}
	if packet.Scope == "" {
		return fmt.Errorf("scope is required")
	}
	if packet.Repo == "" {
		return fmt.Errorf("repo is required")
	}
	if packet.BranchPolicy == "" {
		return fmt.Errorf("branch_policy is required")
	}
	if len(packet.AcceptanceTests) == 0 {
		return fmt.Errorf("acceptance_tests are required")
	}
	if packet.CommitPolicy == "" {
		return fmt.Errorf("commit_policy is required")
	}
	if packet.ReportingContract == nil {
		packet.ReportingContract = make(map[string]string)
	}
	if packet.EscalationPolicy == "" {
		packet.EscalationPolicy = "escalate_to_human"
	}
	return nil
}

// generateID creates a unique task ID.
func generateID() string {
	return fmt.Sprintf("task-%d", time.Now().UnixNano())
}
