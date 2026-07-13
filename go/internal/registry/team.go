// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// TeamStatus / MemberStatus enums and TeamManager: lifecycle of coordinated sub-agent teams including creation, member status tracking, pause/resume, completion, failure handling, and disk persistence.
package registry

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// TeamStatus represents the current state of a team.
type TeamStatus string

const (
	TeamActive    TeamStatus = "active"
	TeamPaused    TeamStatus = "paused"
	TeamCompleted TeamStatus = "completed"
	TeamFailed    TeamStatus = "failed"
)

// MemberStatus represents the current state of a team member.
type MemberStatus string

const (
	MemberPending   MemberStatus = "pending"
	MemberRunning   MemberStatus = "running"
	MemberCompleted MemberStatus = "completed"
	MemberFailed    MemberStatus = "failed"
)

// TeamMember represents a sub-agent or worker assigned to a team.
type TeamMember struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Status   MemberStatus `json:"status"`
	TaskID   string       `json:"task_id,omitempty"`
	Assigned time.Time    `json:"assigned_at"`
}

// Team represents a group of sub-agents working on related tasks.
type Team struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Members   []TeamMember `json:"members"`
	Status    TeamStatus   `json:"status"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

// NewTeam creates a new team with the given name and members.
func NewTeam(name string, memberNames []string) *Team {
	now := time.Now()
	members := make([]TeamMember, 0, len(memberNames))
	for _, mn := range memberNames {
		members = append(members, TeamMember{
			ID:       fmt.Sprintf("member-%d", len(members)+1),
			Name:     mn,
			Status:   MemberPending,
			Assigned: now,
		})
	}

	return &Team{
		ID:        generateTeamID(),
		Name:      name,
		Members:   members,
		Status:    TeamActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// Manager handles team lifecycle and persistence.
type Manager struct {
	mu        sync.Mutex
	teams     map[string]*Team
	storePath string
}

// NewTeamManager creates a new team manager with the given store path.
func NewTeamManager(storePath string) *Manager {
	return &Manager{
		teams:     make(map[string]*Team),
		storePath: storePath,
	}
}

// CreateTeam creates a new team from a name and member list.
func (m *Manager) CreateTeam(name string, memberNames []string) (*Team, error) {
	if name == "" {
		return nil, fmt.Errorf("team name is required")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	team := NewTeam(name, memberNames)
	m.teams[team.ID] = team
	return cloneTeam(team), m.saveLocked()
}

// GetTeam retrieves a team by ID.
func (m *Manager) GetTeam(id string) (*Team, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	team, ok := m.teams[id]
	if !ok {
		return nil, fmt.Errorf("team %s not found", id)
	}
	return cloneTeam(team), nil
}

// UpdateMemberStatus updates the status of a team member.
func (m *Manager) UpdateMemberStatus(teamID, memberID string, status MemberStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	team, ok := m.teams[teamID]
	if !ok {
		return fmt.Errorf("team %s not found", teamID)
	}

	for i, mem := range team.Members {
		if mem.ID == memberID {
			team.Members[i].Status = status
			team.UpdatedAt = time.Now()
			return m.saveLocked()
		}
	}
	return fmt.Errorf("member %s not found in team %s", memberID, teamID)
}

// AssignTaskToMember assigns a task to a specific team member.
func (m *Manager) AssignTaskToMember(teamID, memberID, taskID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	team, ok := m.teams[teamID]
	if !ok {
		return fmt.Errorf("team %s not found", teamID)
	}

	for i, mem := range team.Members {
		if mem.ID == memberID {
			team.Members[i].TaskID = taskID
			team.Members[i].Status = MemberRunning
			team.UpdatedAt = time.Now()
			return m.saveLocked()
		}
	}
	return fmt.Errorf("member %s not found in team %s", memberID, teamID)
}

// ListTeams returns all teams.
func (m *Manager) ListTeams() ([]*Team, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	result := make([]*Team, 0, len(m.teams))
	for _, team := range m.teams {
		result = append(result, cloneTeam(team))
	}
	return result, nil
}

// DeleteTeam removes a team by ID.
func (m *Manager) DeleteTeam(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.teams[id]; !ok {
		return fmt.Errorf("team %s not found", id)
	}

	delete(m.teams, id)
	return m.saveLocked()
}

// LoadTeams loads persisted teams from disk.
func (m *Manager) LoadTeams() error {
	if m.storePath == "" {
		return nil
	}
	data, err := os.ReadFile(m.storePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // No store file yet
		}
		return fmt.Errorf("read team store: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	var teams []*Team
	if err := json.Unmarshal(data, &teams); err != nil {
		return fmt.Errorf("parse team store: %w", err)
	}

	loaded := make(map[string]*Team, len(teams))
	for _, t := range teams {
		if t == nil || t.ID == "" {
			continue
		}
		loaded[t.ID] = cloneTeam(t)
	}
	m.teams = loaded
	return nil
}

// save persists the current team state to disk.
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

	teams := make([]*Team, 0, len(m.teams))
	for _, t := range m.teams {
		teams = append(teams, cloneTeam(t))
	}

	data, err := json.MarshalIndent(teams, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal teams: %w", err)
	}

	return os.WriteFile(m.storePath, data, 0644)
}

// cloneTeam implements the clone team operation.
func cloneTeam(team *Team) *Team {
	if team == nil {
		return nil
	}
	cp := *team
	cp.Members = append([]TeamMember(nil), team.Members...)
	return &cp
}

// generateTeamID creates a unique team ID.
func generateTeamID() string {
	return fmt.Sprintf("team-%d", time.Now().UnixNano())
}
