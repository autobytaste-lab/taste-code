// TeamStatus enum (Active/Paused/Completed/Failed) used by both runtime and registry packages to coordinate sub-agent team lifecycle states during parallel task execution.
package runtime

import (
	"fmt"
	"sync"
	"time"
)

// TeamStatus represents the lifecycle state of a team.
type TeamStatus int

const (
	TeamCreated TeamStatus = iota
	TeamRunning
	TeamCompleted
	TeamFailed
	TeamDeleted
)

func (s TeamStatus) String() string {
	switch s {
	case TeamCreated:
		return "created"
	case TeamRunning:
		return "running"
	case TeamCompleted:
		return "completed"
	case TeamFailed:
		return "failed"
	case TeamDeleted:
		return "deleted"
	default:
		return fmt.Sprintf("team_status(%d)", s)
	}
}

// Team represents a group of parallel tasks.
type Team struct {
	TeamID    string
	Name      string
	TaskIDs   []string
	AgentIDs  []string
	Status    TeamStatus
	CreatedAt uint64
	UpdatedAt uint64
}

// TeamRegistry provides thread-safe in-memory team lifecycle management.
type TeamRegistry struct {
	mu      sync.Mutex
	teams   map[string]Team
	counter uint64
}

func NewTeamRegistry() *TeamRegistry {
	return &TeamRegistry{
		teams: make(map[string]Team),
	}
}

// Create creates a new team with the given name, task IDs, and optional agent IDs.
func (r *TeamRegistry) Create(name string, taskIDs []string, agentIDs ...[]string) Team {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.counter++
	ts := uint64(time.Now().Unix())
	teamID := fmt.Sprintf("team_%08x_%d", ts, r.counter)
	ids := []string(nil)
	status := TeamCreated
	if len(agentIDs) > 0 {
		ids = append(ids, agentIDs[0]...)
		if len(ids) > 0 {
			status = TeamRunning
		}
	}
	team := Team{
		TeamID:    teamID,
		Name:      name,
		TaskIDs:   append([]string(nil), taskIDs...),
		AgentIDs:  ids,
		Status:    status,
		CreatedAt: ts,
		UpdatedAt: ts,
	}
	r.teams[teamID] = team
	return team
}

// Get retrieves a team by ID.
func (r *TeamRegistry) Get(teamID string) (Team, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	team, ok := r.teams[teamID]
	return team, ok
}

// UpdateStatus updates a team status if the team exists.
func (r *TeamRegistry) UpdateStatus(teamID string, status TeamStatus) (Team, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	team, ok := r.teams[teamID]
	if !ok {
		return Team{}, false
	}
	team.Status = status
	team.UpdatedAt = uint64(time.Now().Unix())
	r.teams[teamID] = team
	return team, true
}

// List returns all teams.
func (r *TeamRegistry) List() []Team {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]Team, 0, len(r.teams))
	for _, t := range r.teams {
		result = append(result, t)
	}
	return result
}

// Delete removes a team by ID. Returns an error if not found.
func (r *TeamRegistry) Delete(teamID string) (Team, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	team, ok := r.teams[teamID]
	if !ok {
		return Team{}, fmt.Errorf("team not found: %s", teamID)
	}
	delete(r.teams, teamID)
	return team, nil
}

// Remove removes a team by ID without error if not found.
func (r *TeamRegistry) Remove(teamID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.teams[teamID]; !ok {
		return false
	}
	delete(r.teams, teamID)
	return true
}

// Len returns the number of teams.
func (r *TeamRegistry) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.teams)
}

// IsEmpty returns true if there are no teams.
func (r *TeamRegistry) IsEmpty() bool {
	return r.Len() == 0
}

// CronScheduleEntry represents a scheduled recurring task in the team context.
type CronScheduleEntry struct {
	CronID      string
	Schedule    string
	Prompt      string
	Description *string
	Enabled     bool
	CreatedAt   uint64
	UpdatedAt   uint64
	LastRunAt   *uint64
	RunCount    uint64
}

var (
	defaultTeamRegistry = NewTeamRegistry()
	defaultCronRegistry = NewCronScheduleRegistry()
)

// CronScheduleRegistry provides thread-safe in-memory cron lifecycle management for teams.
type CronScheduleRegistry struct {
	mu      sync.Mutex
	entries map[string]CronScheduleEntry
	counter uint64
}

func NewCronScheduleRegistry() *CronScheduleRegistry {
	return &CronScheduleRegistry{
		entries: make(map[string]CronScheduleEntry),
	}
}

// Create creates a new cron schedule entry with the given schedule and prompt.
func (r *CronScheduleRegistry) Create(schedule, prompt string, description *string) CronScheduleEntry {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.counter++
	ts := uint64(time.Now().Unix())
	cronID := fmt.Sprintf("cron_%08x_%d", ts, r.counter)
	entry := CronScheduleEntry{
		CronID:      cronID,
		Schedule:    schedule,
		Prompt:      prompt,
		Description: description,
		Enabled:     true,
		CreatedAt:   ts,
		UpdatedAt:   ts,
	}
	r.entries[cronID] = entry
	return entry
}

// Get retrieves a cron schedule entry by ID.
func (r *CronScheduleRegistry) Get(cronID string) (CronScheduleEntry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.entries[cronID]
	return entry, ok
}

// List returns all cron schedule entries, optionally filtered to enabled only.
func (r *CronScheduleRegistry) List(enabledOnly bool) []CronScheduleEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]CronScheduleEntry, 0, len(r.entries))
	for _, e := range r.entries {
		if !enabledOnly || e.Enabled {
			result = append(result, e)
		}
	}
	return result
}

// Delete removes a cron schedule entry by ID. Returns an error if not found.
func (r *CronScheduleRegistry) Delete(cronID string) (CronScheduleEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.entries[cronID]
	if !ok {
		return CronScheduleEntry{}, fmt.Errorf("cron not found: %s", cronID)
	}
	delete(r.entries, cronID)
	return entry, nil
}

// Disable disables a cron schedule entry without removing it. Returns an error if not found.
func (r *CronScheduleRegistry) Disable(cronID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.entries[cronID]
	if !ok {
		return fmt.Errorf("cron not found: %s", cronID)
	}
	entry.Enabled = false
	entry.UpdatedAt = uint64(time.Now().Unix())
	r.entries[cronID] = entry
	return nil
}

// RecordRun records a cron execution, updating run count and last run timestamp.
func (r *CronScheduleRegistry) RecordRun(cronID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.entries[cronID]
	if !ok {
		return fmt.Errorf("cron not found: %s", cronID)
	}
	now := uint64(time.Now().Unix())
	entry.LastRunAt = &now
	entry.RunCount++
	entry.UpdatedAt = now
	r.entries[cronID] = entry
	return nil
}

// Len returns the number of cron schedule entries.
func (r *CronScheduleRegistry) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.entries)
}

// IsEmpty returns true if there are no cron schedule entries.
func (r *CronScheduleRegistry) IsEmpty() bool {
	return r.Len() == 0
}
