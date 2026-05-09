package gateway

import (
	"context"
	"sort"
	"sync"
)

type Repository interface {
	OwnerRepository
	DeviceRepository
	ProjectRepository
	WorkerRepository
	SessionRepository
	AuditRepository
	SuperpowerRepository
}

type OwnerRepository interface {
	SaveOwner(context.Context, LocalUser) error
	GetOwner(context.Context) (LocalUser, bool, error)
}

type DeviceRepository interface {
	SaveDevice(context.Context, PairedDevice) error
	GetDevice(context.Context, DeviceID) (PairedDevice, bool, error)
	ListDevices(context.Context) ([]PairedDevice, error)
}

type ProjectRepository interface {
	SaveProject(context.Context, Project) error
	GetProject(context.Context, ProjectID) (Project, bool, error)
	ListProjects(context.Context) ([]Project, error)
}

type WorkerRepository interface {
	SaveWorker(context.Context, WorkerRecord) error
	GetWorker(context.Context, WorkerID) (WorkerRecord, bool, error)
	ListWorkers(context.Context) ([]WorkerRecord, error)
}

type SessionRepository interface {
	SaveSession(context.Context, GatewaySession) error
	GetSession(context.Context, SessionID) (GatewaySession, bool, error)
	ListSessions(context.Context, ProjectID) ([]GatewaySession, error)
}

type AuditRepository interface {
	InsertAuditEvent(context.Context, AuditEvent) error
	ListAuditEvents(context.Context, int) ([]AuditEvent, error)
	DeleteAuditEventsBefore(context.Context, string) (int64, error)
}

type SuperpowerRepository interface {
	SaveSuperpowerState(context.Context, SuperpowerProjectState) error
	GetSuperpowerState(context.Context, ProjectID) (SuperpowerProjectState, bool, error)
}

type MemoryRepository struct {
	mu         sync.Mutex
	owner      *LocalUser
	devices    map[DeviceID]PairedDevice
	projects   map[ProjectID]Project
	workers    map[WorkerID]WorkerRecord
	sessions   map[SessionID]GatewaySession
	audit      []AuditEvent
	superpower map[ProjectID]SuperpowerProjectState
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		devices:    map[DeviceID]PairedDevice{},
		projects:   map[ProjectID]Project{},
		workers:    map[WorkerID]WorkerRecord{},
		sessions:   map[SessionID]GatewaySession{},
		audit:      []AuditEvent{},
		superpower: map[ProjectID]SuperpowerProjectState{},
	}
}

func (r *MemoryRepository) SaveOwner(_ context.Context, owner LocalUser) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copy := owner
	r.owner = &copy
	return nil
}

func (r *MemoryRepository) GetOwner(_ context.Context) (LocalUser, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.owner == nil {
		return LocalUser{}, false, nil
	}
	return *r.owner, true, nil
}

func (r *MemoryRepository) SaveDevice(_ context.Context, device PairedDevice) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.devices[device.ID] = device
	return nil
}

func (r *MemoryRepository) GetDevice(_ context.Context, id DeviceID) (PairedDevice, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	device, ok := r.devices[id]
	return device, ok, nil
}

func (r *MemoryRepository) ListDevices(_ context.Context) ([]PairedDevice, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]PairedDevice, 0, len(r.devices))
	for _, device := range r.devices {
		out = append(out, device)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *MemoryRepository) SaveProject(_ context.Context, project Project) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.projects[project.ID] = project
	return nil
}

func (r *MemoryRepository) GetProject(_ context.Context, id ProjectID) (Project, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	project, ok := r.projects[id]
	return project, ok, nil
}

func (r *MemoryRepository) ListProjects(_ context.Context) ([]Project, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Project, 0, len(r.projects))
	for _, project := range r.projects {
		out = append(out, project)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *MemoryRepository) SaveWorker(_ context.Context, worker WorkerRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.workers[worker.ID] = worker
	return nil
}

func (r *MemoryRepository) GetWorker(_ context.Context, id WorkerID) (WorkerRecord, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	worker, ok := r.workers[id]
	return worker, ok, nil
}

func (r *MemoryRepository) ListWorkers(_ context.Context) ([]WorkerRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]WorkerRecord, 0, len(r.workers))
	for _, worker := range r.workers {
		out = append(out, worker)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *MemoryRepository) SaveSession(_ context.Context, session GatewaySession) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions[session.ID] = session
	return nil
}

func (r *MemoryRepository) GetSession(_ context.Context, id SessionID) (GatewaySession, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	session, ok := r.sessions[id]
	return session, ok, nil
}

func (r *MemoryRepository) ListSessions(_ context.Context, projectID ProjectID) ([]GatewaySession, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []GatewaySession{}
	for _, session := range r.sessions {
		if session.ProjectID == projectID {
			out = append(out, session)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *MemoryRepository) InsertAuditEvent(_ context.Context, event AuditEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.audit = append(r.audit, event)
	return nil
}

func (r *MemoryRepository) ListAuditEvents(_ context.Context, limit int) ([]AuditEvent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit <= 0 || limit > len(r.audit) {
		limit = len(r.audit)
	}
	out := make([]AuditEvent, 0, limit)
	for i := len(r.audit) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, r.audit[i])
	}
	return out, nil
}

func (r *MemoryRepository) DeleteAuditEventsBefore(_ context.Context, cutoff string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	kept := r.audit[:0]
	var deleted int64
	for _, event := range r.audit {
		if event.CreatedAt.Format("2006-01-02T15:04:05.999999999Z07:00") < cutoff {
			deleted++
			continue
		}
		kept = append(kept, event)
	}
	r.audit = kept
	return deleted, nil
}

func cloneSuperpowerState(state SuperpowerProjectState) SuperpowerProjectState {
	clone := state
	if state.Milestones != nil {
		clone.Milestones = make(map[string]bool, len(state.Milestones))
		for key, value := range state.Milestones {
			clone.Milestones[key] = value
		}
	} else {
		clone.Milestones = map[string]bool{}
	}
	if state.AvailableActions != nil {
		clone.AvailableActions = append([]SuperpowerAction(nil), state.AvailableActions...)
	}
	if state.SelectedSkills != nil {
		clone.SelectedSkills = append([]string(nil), state.SelectedSkills...)
	}
	if state.LastError != nil {
		last := *state.LastError
		if state.LastError.MissingPrerequisites != nil {
			last.MissingPrerequisites = append([]string(nil), state.LastError.MissingPrerequisites...)
		}
		clone.LastError = &last
	}
	return clone
}

func (r *MemoryRepository) SaveSuperpowerState(_ context.Context, state SuperpowerProjectState) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.superpower[state.ProjectID] = cloneSuperpowerState(state)
	return nil
}

func (r *MemoryRepository) GetSuperpowerState(_ context.Context, projectID ProjectID) (SuperpowerProjectState, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.superpower[projectID]
	if !ok {
		return SuperpowerProjectState{}, false, nil
	}
	return cloneSuperpowerState(state), true, nil
}
