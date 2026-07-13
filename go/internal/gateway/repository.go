// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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
	AutoByTasteRepository
	RuntimeAuthRepository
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

type AutoByTasteRepository interface {
	SaveAutoByTastetate(context.Context, AutoByTasteProjectState) error
	GetAutoByTastetate(context.Context, ProjectID) (AutoByTasteProjectState, bool, error)
}

type RuntimeAuthRepository interface {
	SaveRuntimeUser(context.Context, RuntimeUser) error
	GetRuntimeUser(context.Context, RuntimeUserID) (RuntimeUser, bool, error)
	GetRuntimeUserByEmail(context.Context, string) (RuntimeUser, bool, error)
	SaveRuntimeIdentity(context.Context, RuntimeIdentity) error
	GetRuntimeIdentity(context.Context, RuntimeIdentityID) (RuntimeIdentity, bool, error)
	GetRuntimeIdentityByProviderSubject(context.Context, AuthProvider, string) (RuntimeIdentity, bool, error)
	ListRuntimeIdentities(context.Context, RuntimeUserID) ([]RuntimeIdentity, error)
	SaveRuntimeAuthSession(context.Context, RuntimeAuthSession) error
	GetRuntimeAuthSession(context.Context, RuntimeAuthSessionID) (RuntimeAuthSession, bool, error)
	GetRuntimeAuthSessionByTokenHash(context.Context, string) (RuntimeAuthSession, bool, error)
	ListRuntimeAuthSessions(context.Context, RuntimeUserID) ([]RuntimeAuthSession, error)
}

type MemoryRepository struct {
	mu                  sync.Mutex
	owner               *LocalUser
	devices             map[DeviceID]PairedDevice
	projects            map[ProjectID]Project
	workers             map[WorkerID]WorkerRecord
	sessions            map[SessionID]GatewaySession
	audit               []AuditEvent
	AutoByTaste          map[ProjectID]AutoByTasteProjectState
	runtimeUsers        map[RuntimeUserID]RuntimeUser
	runtimeIdentities   map[RuntimeIdentityID]RuntimeIdentity
	runtimeAuthSessions map[RuntimeAuthSessionID]RuntimeAuthSession
}

// NewMemoryRepository constructs and returns memory repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		devices:             map[DeviceID]PairedDevice{},
		projects:            map[ProjectID]Project{},
		workers:             map[WorkerID]WorkerRecord{},
		sessions:            map[SessionID]GatewaySession{},
		audit:               []AuditEvent{},
		AutoByTaste:          map[ProjectID]AutoByTasteProjectState{},
		runtimeUsers:        map[RuntimeUserID]RuntimeUser{},
		runtimeIdentities:   map[RuntimeIdentityID]RuntimeIdentity{},
		runtimeAuthSessions: map[RuntimeAuthSessionID]RuntimeAuthSession{},
	}
}

// MemoryRepository.SaveOwner persists data for owner for the MemoryRepository receiver.
func (r *MemoryRepository) SaveOwner(_ context.Context, owner LocalUser) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copy := owner
	r.owner = &copy
	return nil
}

// MemoryRepository.GetOwner returns owner for the MemoryRepository receiver.
func (r *MemoryRepository) GetOwner(_ context.Context) (LocalUser, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.owner == nil {
		return LocalUser{}, false, nil
	}
	return *r.owner, true, nil
}

// MemoryRepository.SaveDevice persists data for device for the MemoryRepository receiver.
func (r *MemoryRepository) SaveDevice(_ context.Context, device PairedDevice) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.devices[device.ID] = device
	return nil
}

// MemoryRepository.GetDevice returns device for the MemoryRepository receiver.
func (r *MemoryRepository) GetDevice(_ context.Context, id DeviceID) (PairedDevice, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	device, ok := r.devices[id]
	return device, ok, nil
}

// MemoryRepository.ListDevices lists devices for the MemoryRepository receiver.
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

// MemoryRepository.SaveProject persists data for project for the MemoryRepository receiver.
func (r *MemoryRepository) SaveProject(_ context.Context, project Project) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.projects[project.ID] = project
	return nil
}

// MemoryRepository.GetProject returns project for the MemoryRepository receiver.
func (r *MemoryRepository) GetProject(_ context.Context, id ProjectID) (Project, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	project, ok := r.projects[id]
	return project, ok, nil
}

// MemoryRepository.ListProjects lists projects for the MemoryRepository receiver.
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

// MemoryRepository.SaveWorker persists data for worker for the MemoryRepository receiver.
func (r *MemoryRepository) SaveWorker(_ context.Context, worker WorkerRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.workers[worker.ID] = worker
	return nil
}

// MemoryRepository.GetWorker returns worker for the MemoryRepository receiver.
func (r *MemoryRepository) GetWorker(_ context.Context, id WorkerID) (WorkerRecord, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	worker, ok := r.workers[id]
	return worker, ok, nil
}

// MemoryRepository.ListWorkers lists workers for the MemoryRepository receiver.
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

// MemoryRepository.SaveSession persists data for session for the MemoryRepository receiver.
func (r *MemoryRepository) SaveSession(_ context.Context, session GatewaySession) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions[session.ID] = session
	return nil
}

// MemoryRepository.GetSession returns session for the MemoryRepository receiver.
func (r *MemoryRepository) GetSession(_ context.Context, id SessionID) (GatewaySession, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	session, ok := r.sessions[id]
	return session, ok, nil
}

// MemoryRepository.ListSessions lists sessions for the MemoryRepository receiver.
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

// MemoryRepository.InsertAuditEvent implements the insert audit event operation for the
// MemoryRepository receiver.
func (r *MemoryRepository) InsertAuditEvent(_ context.Context, event AuditEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.audit = append(r.audit, event)
	return nil
}

// MemoryRepository.ListAuditEvents lists audit events for the MemoryRepository receiver.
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

// MemoryRepository.DeleteAuditEventsBefore deletes audit events before for the
// MemoryRepository receiver.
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

// cloneAutoByTastetate implements the clone AutoByTaste state operation.
func cloneAutoByTastetate(state AutoByTasteProjectState) AutoByTasteProjectState {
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
		clone.AvailableActions = append([]AutoByTasteAction(nil), state.AvailableActions...)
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

// MemoryRepository.SaveAutoByTastetate persists data for AutoByTaste state for the
// MemoryRepository receiver.
func (r *MemoryRepository) SaveAutoByTastetate(_ context.Context, state AutoByTasteProjectState) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.AutoByTaste[state.ProjectID] = cloneAutoByTastetate(state)
	return nil
}

// MemoryRepository.GetAutoByTastetate returns AutoByTaste state for the MemoryRepository receiver.
func (r *MemoryRepository) GetAutoByTastetate(_ context.Context, projectID ProjectID) (AutoByTasteProjectState, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.AutoByTaste[projectID]
	if !ok {
		return AutoByTasteProjectState{}, false, nil
	}
	return cloneAutoByTastetate(state), true, nil
}

// cloneRuntimeIdentity implements the clone runtime identity operation.
func cloneRuntimeIdentity(identity RuntimeIdentity) RuntimeIdentity {
	identity.Groups = append([]string(nil), identity.Groups...)
	return identity
}

// MemoryRepository.SaveRuntimeUser persists data for runtime user for the MemoryRepository receiver.
func (r *MemoryRepository) SaveRuntimeUser(_ context.Context, user RuntimeUser) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runtimeUsers[user.ID] = user
	return nil
}

// MemoryRepository.GetRuntimeUser returns runtime user for the MemoryRepository receiver.
func (r *MemoryRepository) GetRuntimeUser(_ context.Context, id RuntimeUserID) (RuntimeUser, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	user, ok := r.runtimeUsers[id]
	return user, ok, nil
}

// MemoryRepository.GetRuntimeUserByEmail returns runtime user by email for the
// MemoryRepository receiver.
func (r *MemoryRepository) GetRuntimeUserByEmail(_ context.Context, email string) (RuntimeUser, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, user := range r.runtimeUsers {
		if user.PrimaryEmail == email {
			return user, true, nil
		}
	}
	return RuntimeUser{}, false, nil
}

// MemoryRepository.SaveRuntimeIdentity persists data for runtime identity for the
// MemoryRepository receiver.
func (r *MemoryRepository) SaveRuntimeIdentity(_ context.Context, identity RuntimeIdentity) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runtimeIdentities[identity.ID] = cloneRuntimeIdentity(identity)
	return nil
}

// MemoryRepository.GetRuntimeIdentity returns runtime identity for the MemoryRepository receiver.
func (r *MemoryRepository) GetRuntimeIdentity(_ context.Context, id RuntimeIdentityID) (RuntimeIdentity, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	identity, ok := r.runtimeIdentities[id]
	return cloneRuntimeIdentity(identity), ok, nil
}

// MemoryRepository.GetRuntimeIdentityByProviderSubject returns runtime identity by provider
// subject for the MemoryRepository receiver.
func (r *MemoryRepository) GetRuntimeIdentityByProviderSubject(_ context.Context, provider AuthProvider, subject string) (RuntimeIdentity, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, identity := range r.runtimeIdentities {
		if identity.Provider == provider && identity.ProviderSubject == subject {
			return cloneRuntimeIdentity(identity), true, nil
		}
	}
	return RuntimeIdentity{}, false, nil
}

// MemoryRepository.ListRuntimeIdentities lists runtime identities for the MemoryRepository receiver.
func (r *MemoryRepository) ListRuntimeIdentities(_ context.Context, userID RuntimeUserID) ([]RuntimeIdentity, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []RuntimeIdentity{}
	for _, identity := range r.runtimeIdentities {
		if identity.UserID == userID {
			out = append(out, cloneRuntimeIdentity(identity))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// MemoryRepository.SaveRuntimeAuthSession persists data for runtime auth session for the
// MemoryRepository receiver.
func (r *MemoryRepository) SaveRuntimeAuthSession(_ context.Context, session RuntimeAuthSession) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runtimeAuthSessions[session.ID] = session
	return nil
}

// MemoryRepository.GetRuntimeAuthSession returns runtime auth session for the MemoryRepository
// receiver.
func (r *MemoryRepository) GetRuntimeAuthSession(_ context.Context, id RuntimeAuthSessionID) (RuntimeAuthSession, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	session, ok := r.runtimeAuthSessions[id]
	return session, ok, nil
}

// MemoryRepository.GetRuntimeAuthSessionByTokenHash returns runtime auth session by token hash
// for the MemoryRepository receiver.
func (r *MemoryRepository) GetRuntimeAuthSessionByTokenHash(_ context.Context, tokenHash string) (RuntimeAuthSession, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, session := range r.runtimeAuthSessions {
		if session.TokenHash == tokenHash {
			return session, true, nil
		}
	}
	return RuntimeAuthSession{}, false, nil
}

// MemoryRepository.ListRuntimeAuthSessions lists runtime auth sessions for the
// MemoryRepository receiver.
func (r *MemoryRepository) ListRuntimeAuthSessions(_ context.Context, userID RuntimeUserID) ([]RuntimeAuthSession, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []RuntimeAuthSession{}
	for _, session := range r.runtimeAuthSessions {
		if session.UserID == userID {
			out = append(out, session)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
