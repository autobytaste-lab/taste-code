// TeamStatus enum (Active/Paused/Completed/Failed) used by both runtime and registry packages to coordinate sub-agent team lifecycle states during parallel task execution.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

func (s TeamStatus) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.String())
}

func (s *TeamStatus) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*s = parseTeamStatus(text)
		return nil
	}
	var numeric int
	if err := json.Unmarshal(data, &numeric); err != nil {
		return err
	}
	*s = TeamStatus(numeric)
	return nil
}

func parseTeamStatus(status string) TeamStatus {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "created":
		return TeamCreated
	case "running":
		return TeamRunning
	case "completed", "complete", "done":
		return TeamCompleted
	case "failed", "error":
		return TeamFailed
	case "deleted":
		return TeamDeleted
	default:
		return TeamCreated
	}
}

// Team represents a group of parallel tasks.
type Team struct {
	TeamID    string     `json:"team_id"`
	Name      string     `json:"name"`
	TaskIDs   []string   `json:"task_ids"`
	AgentIDs  []string   `json:"agent_ids"`
	Status    TeamStatus `json:"status"`
	CreatedAt uint64     `json:"created_at"`
	UpdatedAt uint64     `json:"updated_at"`
}

// TeamRegistry provides thread-safe in-memory team lifecycle management.
type TeamRegistry struct {
	mu       sync.Mutex
	teams    map[string]Team
	counter  uint64
	storeDir string
}

func NewTeamRegistry() *TeamRegistry {
	r := &TeamRegistry{
		teams:    make(map[string]Team),
		storeDir: defaultTeamStoreDir(),
	}
	r.loadPersistedTeams()
	return r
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
	_ = r.persistTeamLocked(team)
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
	_ = r.persistTeamLocked(team)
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
	_ = r.removeTeamLocked(teamID)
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
	_ = r.removeTeamLocked(teamID)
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

func defaultTeamStoreDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".tastecode", "teams")
}

func teamManifestPath(storeDir, teamID string) string {
	if storeDir == "" || teamID == "" {
		return ""
	}
	return filepath.Join(storeDir, teamID+".json")
}

func (r *TeamRegistry) loadPersistedTeams() {
	if r.storeDir == "" {
		return
	}
	entries, err := os.ReadDir(r.storeDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(r.storeDir, entry.Name()))
		if err != nil {
			continue
		}
		var team Team
		if err := json.Unmarshal(data, &team); err != nil || team.TeamID == "" {
			continue
		}
		r.teams[team.TeamID] = sanitizePersistedTeam(team)
		r.counter++
	}
}

func sanitizePersistedTeam(team Team) Team {
	team.TaskIDs = append([]string(nil), team.TaskIDs...)
	team.AgentIDs = append([]string(nil), team.AgentIDs...)
	if team.Status == TeamDeleted {
		team.Status = TeamDeleted
	}
	return team
}

func (r *TeamRegistry) persistTeamLocked(team Team) error {
	path := teamManifestPath(r.storeDir, team.TeamID)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(team, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func (r *TeamRegistry) removeTeamLocked(teamID string) error {
	path := teamManifestPath(r.storeDir, teamID)
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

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
