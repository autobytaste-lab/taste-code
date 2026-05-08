# Local-First API Runtime Gateway Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a local-first API runtime gateway foundation with single-owner auth, device pairing, project-scoped workers, audit logging, and REST status endpoints.

**Architecture:** Add a new `internal/gateway` package alongside `internal/webui`. Keep handlers thin, put business logic in services, keep storage behind repositories, and use interfaces for workers, sandboxing, and future cloud migration. V1 uses SQLite locally, REST control APIs, and testable in-process worker abstractions before deeper runtime integration.

**Tech Stack:** Go 1.24, `net/http`, `httptest`, `database/sql`, `modernc.org/sqlite`, existing TasteCode runtime/session packages, standard-library crypto and JSON packages.

---

## Scope check

The approved spec covers several subsystems: gateway server, auth/pairing, persistence, project scoping, workers, audit, sandbox status, and streaming. This plan keeps the first implementation as a working gateway foundation. It does not move all existing Web API behavior into the gateway and does not implement cloud broker behavior. Each task produces independently testable code.

## File structure

Create these focused files:

- `internal/gateway/types.go` — domain models, constants, structured error response types.
- `internal/gateway/repository.go` — repository interfaces and in-memory repository used by service tests.
- `internal/gateway/sqlite_store.go` — SQLite repository implementation and schema migration.
- `internal/gateway/auth.go` — owner bootstrap, pairing code lifecycle, credential issuance, credential validation, revocation.
- `internal/gateway/audit.go` — audit service, redaction helpers, retention cutoff calculation.
- `internal/gateway/project.go` — project registration, path validation, project lookup.
- `internal/gateway/worker.go` — worker manager interface, in-process project worker registry, memory-pressure policy hook.
- `internal/gateway/sandbox.go` — sandbox adapter interface and macOS-first/degraded status adapter.
- `internal/gateway/server.go` — HTTP router, auth middleware, structured errors, health/auth/project/audit endpoints.
- `internal/gateway/sse.go` — SSE writer helper and a status event stream endpoint.
- `internal/gateway/*_test.go` — package-level tests for every service and handler.
- `cmd/tastecode/main.go` — later wire a gateway start command after package behavior is tested.
- `internal/cli/help.go` and `internal/cli/args.go` — later expose gateway command help and argument parsing if the existing CLI parser requires it.

Modify existing files only after `internal/gateway` is tested:

- `cmd/tastecode/main.go` — add `gateway` command entry point.
- `README.md` — document local gateway smoke test commands.

---

### Task 1: Gateway domain types and structured errors

**Files:**
- Create: `internal/gateway/types.go`
- Test: `internal/gateway/types_test.go`

- [ ] **Step 1: Write the failing test**

Create `internal/gateway/types_test.go`:

```go
package gateway

import (
	"encoding/json"
	"testing"
	"time"
)

func TestGatewayErrorJSON(t *testing.T) {
	err := GatewayError{
		Code:      "unauthenticated",
		Message:   "pair a device before using this endpoint",
		RequestID: "req-123",
		Details:   map[string]any{"auth": "required"},
	}

	data, marshalErr := json.Marshal(err)
	if marshalErr != nil {
		t.Fatalf("marshal error: %v", marshalErr)
	}

	var decoded map[string]any
	if unmarshalErr := json.Unmarshal(data, &decoded); unmarshalErr != nil {
		t.Fatalf("unmarshal error: %v", unmarshalErr)
	}
	if decoded["code"] != "unauthenticated" {
		t.Fatalf("code = %v", decoded["code"])
	}
	if decoded["message"] != "pair a device before using this endpoint" {
		t.Fatalf("message = %v", decoded["message"])
	}
	if decoded["request_id"] != "req-123" {
		t.Fatalf("request_id = %v", decoded["request_id"])
	}
}

func TestModelDefaultsAreExplicit(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	device := PairedDevice{ID: "dev-1", OwnerID: "owner", Label: "MacBook", CreatedAt: now, LastSeenAt: now}
	if device.RevokedAt != nil {
		t.Fatalf("new device should not be revoked")
	}
	project := Project{ID: "proj-1", WorkspacePath: "/tmp/work", Trusted: true, SandboxProfile: SandboxProfileMacOS}
	if project.SandboxProfile != SandboxProfileMacOS {
		t.Fatalf("sandbox profile = %q", project.SandboxProfile)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestGatewayErrorJSON|TestModelDefaultsAreExplicit' -count=1
```

Expected: FAIL because package `internal/gateway` or the referenced types do not exist.

- [ ] **Step 3: Add the domain types**

Create `internal/gateway/types.go`:

```go
package gateway

import "time"

type OwnerID string
type DeviceID string
type ProjectID string
type WorkerID string
type SessionID string

type SandboxProfile string

const (
	SandboxProfileMacOS    SandboxProfile = "macos"
	SandboxProfileDegraded SandboxProfile = "degraded"
)

type WorkerState string

const (
	WorkerStateStarting WorkerState = "starting"
	WorkerStateReady    WorkerState = "ready"
	WorkerStateStopping WorkerState = "stopping"
	WorkerStateStopped  WorkerState = "stopped"
	WorkerStateDegraded WorkerState = "degraded"
)

type AuditEventType string

const (
	AuditPairingStarted   AuditEventType = "pairing_started"
	AuditPairingCompleted AuditEventType = "pairing_completed"
	AuditPairingFailed    AuditEventType = "pairing_failed"
	AuditDeviceRevoked    AuditEventType = "device_revoked"
	AuditProjectOpened    AuditEventType = "project_opened"
	AuditWorkerStarted    AuditEventType = "worker_started"
	AuditWorkerStopped    AuditEventType = "worker_stopped"
	AuditFileOperation    AuditEventType = "file_operation"
	AuditToolOperation    AuditEventType = "tool_operation"
)

type LocalUser struct {
	ID        OwnerID   `json:"id"`
	CreatedAt time.Time `json:"created_at"`
}

type PairedDevice struct {
	ID             DeviceID   `json:"id"`
	OwnerID        OwnerID    `json:"owner_id"`
	Label          string     `json:"label"`
	CredentialHash string     `json:"-"`
	CreatedAt      time.Time  `json:"created_at"`
	LastSeenAt     time.Time  `json:"last_seen_at"`
	RevokedAt      *time.Time `json:"revoked_at,omitempty"`
}

type Project struct {
	ID             ProjectID      `json:"id"`
	WorkspacePath  string         `json:"workspace_path"`
	DisplayName    string         `json:"display_name"`
	Trusted        bool           `json:"trusted"`
	SandboxProfile SandboxProfile `json:"sandbox_profile"`
	ActiveWorkerID WorkerID       `json:"active_worker_id,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
	LastOpenedAt   time.Time      `json:"last_opened_at"`
}

type GatewaySession struct {
	ID               SessionID `json:"id"`
	ProjectID        ProjectID `json:"project_id"`
	TasteCodeSession string    `json:"tastecode_session"`
	CreatedAt        time.Time `json:"created_at"`
	LastUsedAt       time.Time `json:"last_used_at"`
}

type WorkerRecord struct {
	ID           WorkerID    `json:"id"`
	ProjectID    ProjectID   `json:"project_id"`
	State        WorkerState `json:"state"`
	PID          int         `json:"pid,omitempty"`
	ResourceNote string      `json:"resource_note,omitempty"`
	StartedAt    time.Time   `json:"started_at"`
	LastUsedAt   time.Time   `json:"last_used_at"`
}

type AuditEvent struct {
	ID        string         `json:"id"`
	Type      AuditEventType `json:"type"`
	ActorID   OwnerID        `json:"actor_id"`
	DeviceID  DeviceID       `json:"device_id,omitempty"`
	ProjectID ProjectID      `json:"project_id,omitempty"`
	SessionID SessionID      `json:"session_id,omitempty"`
	Target    string         `json:"target"`
	Result    string         `json:"result"`
	RequestID string         `json:"request_id"`
	Details   map[string]any `json:"details,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

type GatewayError struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	RequestID string         `json:"request_id"`
	Details   map[string]any `json:"details,omitempty"`
}
```

- [ ] **Step 4: Run the test to verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestGatewayErrorJSON|TestModelDefaultsAreExplicit' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/gateway/types.go internal/gateway/types_test.go
git commit -m "feat: add gateway domain types"
```

---

### Task 2: Repository interfaces and in-memory store

**Files:**
- Create: `internal/gateway/repository.go`
- Test: `internal/gateway/repository_test.go`

- [ ] **Step 1: Write the failing repository tests**

Create `internal/gateway/repository_test.go`:

```go
package gateway

import (
	"context"
	"testing"
	"time"
)

func TestMemoryRepositoryOwnerDeviceProjectAudit(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()

	owner := LocalUser{ID: "owner-local", CreatedAt: now}
	if err := repo.SaveOwner(ctx, owner); err != nil {
		t.Fatalf("SaveOwner: %v", err)
	}
	gotOwner, ok, err := repo.GetOwner(ctx)
	if err != nil || !ok {
		t.Fatalf("GetOwner ok=%v err=%v", ok, err)
	}
	if gotOwner.ID != owner.ID {
		t.Fatalf("owner id = %q", gotOwner.ID)
	}

	device := PairedDevice{ID: "dev-1", OwnerID: owner.ID, Label: "Phone", CredentialHash: "hash", CreatedAt: now, LastSeenAt: now}
	if err := repo.SaveDevice(ctx, device); err != nil {
		t.Fatalf("SaveDevice: %v", err)
	}
	devices, err := repo.ListDevices(ctx)
	if err != nil {
		t.Fatalf("ListDevices: %v", err)
	}
	if len(devices) != 1 || devices[0].ID != "dev-1" {
		t.Fatalf("devices = %#v", devices)
	}

	project := Project{ID: "proj-1", WorkspacePath: "/tmp/project", DisplayName: "project", Trusted: true, SandboxProfile: SandboxProfileMacOS, CreatedAt: now, LastOpenedAt: now}
	if err := repo.SaveProject(ctx, project); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	gotProject, ok, err := repo.GetProject(ctx, "proj-1")
	if err != nil || !ok {
		t.Fatalf("GetProject ok=%v err=%v", ok, err)
	}
	if gotProject.WorkspacePath != "/tmp/project" {
		t.Fatalf("workspace = %q", gotProject.WorkspacePath)
	}

	event := AuditEvent{ID: "audit-1", Type: AuditProjectOpened, ActorID: owner.ID, ProjectID: project.ID, Target: "/tmp/project", Result: "success", RequestID: "req-1", CreatedAt: now}
	if err := repo.InsertAuditEvent(ctx, event); err != nil {
		t.Fatalf("InsertAuditEvent: %v", err)
	}
	events, err := repo.ListAuditEvents(ctx, 10)
	if err != nil {
		t.Fatalf("ListAuditEvents: %v", err)
	}
	if len(events) != 1 || events[0].ID != "audit-1" {
		t.Fatalf("events = %#v", events)
	}
}
```

- [ ] **Step 2: Run the test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run TestMemoryRepositoryOwnerDeviceProjectAudit -count=1
```

Expected: FAIL because `NewMemoryRepository` and repository methods do not exist.

- [ ] **Step 3: Add repository interfaces and in-memory implementation**

Create `internal/gateway/repository.go`:

```go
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

type MemoryRepository struct {
	mu       sync.Mutex
	owner    *LocalUser
	devices  map[DeviceID]PairedDevice
	projects map[ProjectID]Project
	workers  map[WorkerID]WorkerRecord
	sessions map[SessionID]GatewaySession
	audit    []AuditEvent
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		devices:  map[DeviceID]PairedDevice{},
		projects: map[ProjectID]Project{},
		workers:  map[WorkerID]WorkerRecord{},
		sessions: map[SessionID]GatewaySession{},
		audit:    []AuditEvent{},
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
```

- [ ] **Step 4: Run the repository tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run TestMemoryRepositoryOwnerDeviceProjectAudit -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/gateway/repository.go internal/gateway/repository_test.go
git commit -m "feat: add gateway repository interfaces"
```

---

### Task 3: Auth service with owner bootstrap and pairing

**Files:**
- Create: `internal/gateway/auth.go`
- Test: `internal/gateway/auth_test.go`

- [ ] **Step 1: Write failing auth tests**

Create `internal/gateway/auth_test.go`:

```go
package gateway

import (
	"context"
	"testing"
	"time"
)

func TestAuthServiceBootstrapPairValidateRevoke(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	clock := func() time.Time { return time.Unix(1700000000, 0).UTC() }
	auth := NewAuthService(repo, clock)

	owner, err := auth.BootstrapOwner(ctx)
	if err != nil {
		t.Fatalf("BootstrapOwner: %v", err)
	}
	if owner.ID == "" {
		t.Fatalf("owner id is empty")
	}

	pairing, err := auth.StartPairing(ctx, owner.ID, "iPhone")
	if err != nil {
		t.Fatalf("StartPairing: %v", err)
	}
	if pairing.Code == "" || pairing.PairingID == "" {
		t.Fatalf("pairing response missing fields: %#v", pairing)
	}

	credential, device, err := auth.CompletePairing(ctx, pairing.PairingID, pairing.Code)
	if err != nil {
		t.Fatalf("CompletePairing: %v", err)
	}
	if credential == "" || device.ID == "" {
		t.Fatalf("credential=%q device=%#v", credential, device)
	}
	if device.CredentialHash == credential {
		t.Fatalf("credential stored in plaintext")
	}

	validated, ok, err := auth.ValidateCredential(ctx, credential)
	if err != nil || !ok {
		t.Fatalf("ValidateCredential ok=%v err=%v", ok, err)
	}
	if validated.ID != device.ID {
		t.Fatalf("validated device = %q", validated.ID)
	}

	if err := auth.RevokeDevice(ctx, device.ID); err != nil {
		t.Fatalf("RevokeDevice: %v", err)
	}
	_, ok, err = auth.ValidateCredential(ctx, credential)
	if err != nil {
		t.Fatalf("ValidateCredential after revoke: %v", err)
	}
	if ok {
		t.Fatalf("revoked credential validated")
	}
}
```

- [ ] **Step 2: Run the auth test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run TestAuthServiceBootstrapPairValidateRevoke -count=1
```

Expected: FAIL because `AuthService` does not exist.

- [ ] **Step 3: Add auth service**

Create `internal/gateway/auth.go`:

```go
package gateway

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"
	"time"
)

type Clock func() time.Time

type PairingSession struct {
	PairingID string    `json:"pairing_id"`
	Code      string    `json:"code"`
	OwnerID   OwnerID   `json:"owner_id"`
	Label     string    `json:"label"`
	ExpiresAt time.Time `json:"expires_at"`
}

type AuthService struct {
	repo     Repository
	clock    Clock
	mu       sync.Mutex
	pairings map[string]PairingSession
}

func NewAuthService(repo Repository, clock Clock) *AuthService {
	if clock == nil {
		clock = time.Now
	}
	return &AuthService{repo: repo, clock: clock, pairings: map[string]PairingSession{}}
}

func (s *AuthService) BootstrapOwner(ctx context.Context) (LocalUser, error) {
	if owner, ok, err := s.repo.GetOwner(ctx); err != nil || ok {
		return owner, err
	}
	owner := LocalUser{ID: OwnerID("owner-" + randomToken(9)), CreatedAt: s.clock().UTC()}
	return owner, s.repo.SaveOwner(ctx, owner)
}

func (s *AuthService) StartPairing(_ context.Context, ownerID OwnerID, label string) (PairingSession, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		label = "paired device"
	}
	session := PairingSession{
		PairingID: "pair-" + randomToken(9),
		Code:      strings.ToUpper(randomToken(4)),
		OwnerID:   ownerID,
		Label:     label,
		ExpiresAt: s.clock().UTC().Add(5 * time.Minute),
	}
	s.mu.Lock()
	s.pairings[session.PairingID] = session
	s.mu.Unlock()
	return session, nil
}

func (s *AuthService) CompletePairing(ctx context.Context, pairingID, code string) (string, PairedDevice, error) {
	s.mu.Lock()
	session, ok := s.pairings[pairingID]
	if ok {
		delete(s.pairings, pairingID)
	}
	s.mu.Unlock()
	if !ok {
		return "", PairedDevice{}, fmt.Errorf("pairing code is invalid")
	}
	if s.clock().UTC().After(session.ExpiresAt) {
		return "", PairedDevice{}, fmt.Errorf("pairing code expired")
	}
	if !strings.EqualFold(strings.TrimSpace(code), session.Code) {
		return "", PairedDevice{}, fmt.Errorf("pairing code is invalid")
	}
	credential := "tcgw_" + randomToken(32)
	now := s.clock().UTC()
	device := PairedDevice{
		ID:             DeviceID("dev-" + randomToken(9)),
		OwnerID:        session.OwnerID,
		Label:          session.Label,
		CredentialHash: hashCredential(credential),
		CreatedAt:      now,
		LastSeenAt:     now,
	}
	if err := s.repo.SaveDevice(ctx, device); err != nil {
		return "", PairedDevice{}, err
	}
	return credential, device, nil
}

func (s *AuthService) ValidateCredential(ctx context.Context, credential string) (PairedDevice, bool, error) {
	hash := hashCredential(credential)
	devices, err := s.repo.ListDevices(ctx)
	if err != nil {
		return PairedDevice{}, false, err
	}
	for _, device := range devices {
		if device.CredentialHash == hash && device.RevokedAt == nil {
			device.LastSeenAt = s.clock().UTC()
			_ = s.repo.SaveDevice(ctx, device)
			return device, true, nil
		}
	}
	return PairedDevice{}, false, nil
}

func (s *AuthService) RevokeDevice(ctx context.Context, id DeviceID) error {
	device, ok, err := s.repo.GetDevice(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("device not found")
	}
	now := s.clock().UTC()
	device.RevokedAt = &now
	return s.repo.SaveDevice(ctx, device)
}

func hashCredential(credential string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(credential)))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func randomToken(bytesLen int) string {
	buf := make([]byte, bytesLen)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}
```

- [ ] **Step 4: Run the auth tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run TestAuthServiceBootstrapPairValidateRevoke -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/gateway/auth.go internal/gateway/auth_test.go
git commit -m "feat: add gateway pairing auth service"
```

---

### Task 4: Audit service with redaction and retention

**Files:**
- Create: `internal/gateway/audit.go`
- Test: `internal/gateway/audit_test.go`

- [ ] **Step 1: Write failing audit tests**

Create `internal/gateway/audit_test.go`:

```go
package gateway

import (
	"context"
	"testing"
	"time"
)

func TestAuditServiceRedactsAndRetains(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	audit := NewAuditService(repo, func() time.Time { return now }, 7*24*time.Hour)

	event, err := audit.Record(ctx, AuditEvent{
		Type:      AuditToolOperation,
		ActorID:   "owner",
		DeviceID:  "dev-1",
		ProjectID: "proj-1",
		Target:    "bash",
		Result:    "success",
		RequestID: "req-1",
		Details: map[string]any{
			"token":      "secret-token",
			"credential": "secret-credential",
			"command":    "pwd",
		},
	})
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if event.ID == "" {
		t.Fatalf("audit id is empty")
	}
	if event.Details["token"] != "[redacted]" {
		t.Fatalf("token detail not redacted: %#v", event.Details)
	}
	if event.Details["credential"] != "[redacted]" {
		t.Fatalf("credential detail not redacted: %#v", event.Details)
	}
	if event.Details["command"] != "pwd" {
		t.Fatalf("command detail changed: %#v", event.Details)
	}
}
```

- [ ] **Step 2: Run the audit test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run TestAuditServiceRedactsAndRetains -count=1
```

Expected: FAIL because `AuditService` does not exist.

- [ ] **Step 3: Add audit service**

Create `internal/gateway/audit.go`:

```go
package gateway

import (
	"context"
	"strings"
	"time"
)

type AuditService struct {
	repo      AuditRepository
	clock     Clock
	retention time.Duration
}

func NewAuditService(repo AuditRepository, clock Clock, retention time.Duration) *AuditService {
	if clock == nil {
		clock = time.Now
	}
	if retention <= 0 {
		retention = 7 * 24 * time.Hour
	}
	return &AuditService{repo: repo, clock: clock, retention: retention}
}

func (s *AuditService) Record(ctx context.Context, event AuditEvent) (AuditEvent, error) {
	if event.ID == "" {
		event.ID = "audit-" + randomToken(9)
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = s.clock().UTC()
	}
	event.Details = redactDetails(event.Details)
	if err := s.repo.InsertAuditEvent(ctx, event); err != nil {
		return AuditEvent{}, err
	}
	return event, nil
}

func (s *AuditService) ListRecent(ctx context.Context, limit int) ([]AuditEvent, error) {
	return s.repo.ListAuditEvents(ctx, limit)
}

func (s *AuditService) Prune(ctx context.Context) (int64, error) {
	cutoff := s.clock().UTC().Add(-s.retention).Format(time.RFC3339Nano)
	return s.repo.DeleteAuditEventsBefore(ctx, cutoff)
}

func redactDetails(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := map[string]any{}
	for key, value := range in {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "token") || strings.Contains(lower, "credential") || strings.Contains(lower, "secret") || strings.Contains(lower, "password") {
			out[key] = "[redacted]"
			continue
		}
		out[key] = value
	}
	return out
}
```

- [ ] **Step 4: Run the audit test**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run TestAuditServiceRedactsAndRetains -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/gateway/audit.go internal/gateway/audit_test.go
git commit -m "feat: add gateway audit service"
```

---

### Task 5: Project service with workspace path boundaries

**Files:**
- Create: `internal/gateway/project.go`
- Test: `internal/gateway/project_test.go`

- [ ] **Step 1: Write failing project tests**

Create `internal/gateway/project_test.go`:

```go
package gateway

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProjectServiceRegistersAndBlocksPathEscape(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	service := NewProjectService(repo, func() time.Time { return now })

	root := t.TempDir()
	inside := filepath.Join(root, "README.md")
	if err := os.WriteFile(inside, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write inside file: %v", err)
	}

	project, err := service.OpenProject(ctx, root, "Demo")
	if err != nil {
		t.Fatalf("OpenProject: %v", err)
	}
	if project.ID == "" || !project.Trusted {
		t.Fatalf("project = %#v", project)
	}

	resolved, err := service.ResolveProjectPath(ctx, project.ID, "README.md")
	if err != nil {
		t.Fatalf("ResolveProjectPath inside: %v", err)
	}
	if resolved != inside {
		t.Fatalf("resolved = %q want %q", resolved, inside)
	}

	if _, err := service.ResolveProjectPath(ctx, project.ID, "../outside.txt"); err == nil {
		t.Fatalf("path escape was allowed")
	}
}
```

- [ ] **Step 2: Run the project test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run TestProjectServiceRegistersAndBlocksPathEscape -count=1
```

Expected: FAIL because `ProjectService` does not exist.

- [ ] **Step 3: Add project service**

Create `internal/gateway/project.go`:

```go
package gateway

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

type ProjectService struct {
	repo  ProjectRepository
	clock Clock
}

func NewProjectService(repo ProjectRepository, clock Clock) *ProjectService {
	if clock == nil {
		clock = time.Now
	}
	return &ProjectService{repo: repo, clock: clock}
}

func (s *ProjectService) OpenProject(ctx context.Context, workspacePath, displayName string) (Project, error) {
	abs, err := filepath.Abs(strings.TrimSpace(workspacePath))
	if err != nil {
		return Project{}, err
	}
	if displayName == "" {
		displayName = filepath.Base(abs)
	}
	now := s.clock().UTC()
	project := Project{
		ID:             ProjectID("proj-" + randomToken(9)),
		WorkspacePath:  abs,
		DisplayName:    displayName,
		Trusted:        true,
		SandboxProfile: SandboxProfileMacOS,
		CreatedAt:      now,
		LastOpenedAt:   now,
	}
	return project, s.repo.SaveProject(ctx, project)
}

func (s *ProjectService) ResolveProjectPath(ctx context.Context, projectID ProjectID, relativePath string) (string, error) {
	project, ok, err := s.repo.GetProject(ctx, projectID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("project not found")
	}
	cleanRel := filepath.Clean(strings.TrimSpace(relativePath))
	if cleanRel == "." || strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
		return "", fmt.Errorf("path escapes project boundary")
	}
	candidate := filepath.Join(project.WorkspacePath, cleanRel)
	rel, err := filepath.Rel(project.WorkspacePath, candidate)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("path escapes project boundary")
	}
	return candidate, nil
}
```

- [ ] **Step 4: Run the project test**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run TestProjectServiceRegistersAndBlocksPathEscape -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/gateway/project.go internal/gateway/project_test.go
git commit -m "feat: add gateway project boundaries"
```

---

### Task 6: Worker manager and sandbox adapter

**Files:**
- Create: `internal/gateway/worker.go`
- Create: `internal/gateway/sandbox.go`
- Test: `internal/gateway/worker_test.go`
- Test: `internal/gateway/sandbox_test.go`

- [ ] **Step 1: Write failing worker and sandbox tests**

Create `internal/gateway/worker_test.go`:

```go
package gateway

import (
	"context"
	"testing"
	"time"
)

func TestWorkerManagerStartsOneWorkerPerProjectAndStopsForMemoryPressure(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	manager := NewWorkerManager(repo, func() time.Time { return now })

	first, err := manager.EnsureWorker(ctx, "proj-1")
	if err != nil {
		t.Fatalf("EnsureWorker first: %v", err)
	}
	second, err := manager.EnsureWorker(ctx, "proj-1")
	if err != nil {
		t.Fatalf("EnsureWorker second: %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("expected worker reuse, got %q and %q", first.ID, second.ID)
	}

	stopped, err := manager.StopIdleForMemoryPressure(ctx, 1)
	if err != nil {
		t.Fatalf("StopIdleForMemoryPressure: %v", err)
	}
	if stopped != 1 {
		t.Fatalf("stopped = %d", stopped)
	}
}
```

Create `internal/gateway/sandbox_test.go`:

```go
package gateway

import "testing"

func TestSandboxAdapterReportsMacOSOrDegraded(t *testing.T) {
	adapter := NewDefaultSandboxAdapter()
	status := adapter.Status()
	if status.Profile != SandboxProfileMacOS && status.Profile != SandboxProfileDegraded {
		t.Fatalf("unexpected sandbox profile %q", status.Profile)
	}
	if status.Message == "" {
		t.Fatalf("sandbox status message is empty")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestWorkerManagerStartsOneWorkerPerProjectAndStopsForMemoryPressure|TestSandboxAdapterReportsMacOSOrDegraded' -count=1
```

Expected: FAIL because worker and sandbox types do not exist.

- [ ] **Step 3: Add worker manager**

Create `internal/gateway/worker.go`:

```go
package gateway

import (
	"context"
	"sort"
	"time"
)

type WorkerManager struct {
	repo  Repository
	clock Clock
}

func NewWorkerManager(repo Repository, clock Clock) *WorkerManager {
	if clock == nil {
		clock = time.Now
	}
	return &WorkerManager{repo: repo, clock: clock}
}

func (m *WorkerManager) EnsureWorker(ctx context.Context, projectID ProjectID) (WorkerRecord, error) {
	workers, err := m.repo.ListWorkers(ctx)
	if err != nil {
		return WorkerRecord{}, err
	}
	now := m.clock().UTC()
	for _, worker := range workers {
		if worker.ProjectID == projectID && worker.State == WorkerStateReady {
			worker.LastUsedAt = now
			return worker, m.repo.SaveWorker(ctx, worker)
		}
	}
	worker := WorkerRecord{ID: WorkerID("worker-" + randomToken(9)), ProjectID: projectID, State: WorkerStateReady, StartedAt: now, LastUsedAt: now}
	return worker, m.repo.SaveWorker(ctx, worker)
}

func (m *WorkerManager) StopIdleForMemoryPressure(ctx context.Context, maxStops int) (int, error) {
	if maxStops <= 0 {
		return 0, nil
	}
	workers, err := m.repo.ListWorkers(ctx)
	if err != nil {
		return 0, err
	}
	ready := []WorkerRecord{}
	for _, worker := range workers {
		if worker.State == WorkerStateReady {
			ready = append(ready, worker)
		}
	}
	sort.Slice(ready, func(i, j int) bool { return ready[i].LastUsedAt.Before(ready[j].LastUsedAt) })
	stopped := 0
	for _, worker := range ready {
		if stopped >= maxStops {
			break
		}
		worker.State = WorkerStateStopped
		worker.ResourceNote = "stopped due to memory pressure"
		if err := m.repo.SaveWorker(ctx, worker); err != nil {
			return stopped, err
		}
		stopped++
	}
	return stopped, nil
}
```

- [ ] **Step 4: Add sandbox adapter**

Create `internal/gateway/sandbox.go`:

```go
package gateway

import "runtime"

type SandboxStatus struct {
	Profile SandboxProfile `json:"profile"`
	Enabled bool           `json:"enabled"`
	Message string         `json:"message"`
}

type SandboxAdapter interface {
	Status() SandboxStatus
}

type DefaultSandboxAdapter struct{}

func NewDefaultSandboxAdapter() DefaultSandboxAdapter {
	return DefaultSandboxAdapter{}
}

func (DefaultSandboxAdapter) Status() SandboxStatus {
	if runtime.GOOS == "darwin" {
		return SandboxStatus{Profile: SandboxProfileMacOS, Enabled: true, Message: "macOS sandbox adapter available for project worker policy"}
	}
	return SandboxStatus{Profile: SandboxProfileDegraded, Enabled: false, Message: "OS sandbox adapter degraded on this platform"}
}
```

- [ ] **Step 5: Run worker and sandbox tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestWorkerManagerStartsOneWorkerPerProjectAndStopsForMemoryPressure|TestSandboxAdapterReportsMacOSOrDegraded' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/gateway/worker.go internal/gateway/sandbox.go internal/gateway/worker_test.go internal/gateway/sandbox_test.go
git commit -m "feat: add gateway worker and sandbox abstractions"
```

---

### Task 7: SQLite repository implementation

**Files:**
- Create: `internal/gateway/sqlite_store.go`
- Test: `internal/gateway/sqlite_store_test.go`

- [ ] **Step 1: Write failing SQLite repository test**

Create `internal/gateway/sqlite_store_test.go`:

```go
package gateway

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestSQLiteRepositoryPersistsOwnerDeviceProjectWorkerAudit(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "gateway.sqlite")
	repo, err := OpenSQLiteRepository(path)
	if err != nil {
		t.Fatalf("OpenSQLiteRepository: %v", err)
	}
	defer repo.Close()

	now := time.Unix(1700000000, 0).UTC()
	owner := LocalUser{ID: "owner", CreatedAt: now}
	if err := repo.SaveOwner(ctx, owner); err != nil {
		t.Fatalf("SaveOwner: %v", err)
	}
	device := PairedDevice{ID: "dev", OwnerID: owner.ID, Label: "Phone", CredentialHash: "hash", CreatedAt: now, LastSeenAt: now}
	if err := repo.SaveDevice(ctx, device); err != nil {
		t.Fatalf("SaveDevice: %v", err)
	}
	project := Project{ID: "proj", WorkspacePath: "/tmp/project", DisplayName: "Project", Trusted: true, SandboxProfile: SandboxProfileMacOS, CreatedAt: now, LastOpenedAt: now}
	if err := repo.SaveProject(ctx, project); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	worker := WorkerRecord{ID: "worker", ProjectID: project.ID, State: WorkerStateReady, StartedAt: now, LastUsedAt: now}
	if err := repo.SaveWorker(ctx, worker); err != nil {
		t.Fatalf("SaveWorker: %v", err)
	}
	if err := repo.InsertAuditEvent(ctx, AuditEvent{ID: "audit", Type: AuditProjectOpened, ActorID: owner.ID, ProjectID: project.ID, Target: project.WorkspacePath, Result: "success", RequestID: "req", CreatedAt: now}); err != nil {
		t.Fatalf("InsertAuditEvent: %v", err)
	}

	gotOwner, ok, err := repo.GetOwner(ctx)
	if err != nil || !ok || gotOwner.ID != owner.ID {
		t.Fatalf("GetOwner owner=%#v ok=%v err=%v", gotOwner, ok, err)
	}
	devices, err := repo.ListDevices(ctx)
	if err != nil || len(devices) != 1 || devices[0].ID != "dev" {
		t.Fatalf("devices=%#v err=%v", devices, err)
	}
	projects, err := repo.ListProjects(ctx)
	if err != nil || len(projects) != 1 || projects[0].ID != "proj" {
		t.Fatalf("projects=%#v err=%v", projects, err)
	}
	workers, err := repo.ListWorkers(ctx)
	if err != nil || len(workers) != 1 || workers[0].ID != "worker" {
		t.Fatalf("workers=%#v err=%v", workers, err)
	}
	events, err := repo.ListAuditEvents(ctx, 10)
	if err != nil || len(events) != 1 || events[0].ID != "audit" {
		t.Fatalf("events=%#v err=%v", events, err)
	}
}
```

- [ ] **Step 2: Run the SQLite test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run TestSQLiteRepositoryPersistsOwnerDeviceProjectWorkerAudit -count=1
```

Expected: FAIL because `OpenSQLiteRepository` does not exist.

- [ ] **Step 3: Add the SQLite repository**

Create `internal/gateway/sqlite_store.go`:

```go
package gateway

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type SQLiteRepository struct { db *sql.DB }

func OpenSQLiteRepository(path string) (*SQLiteRepository, error) {
	if path == "" { return nil, fmt.Errorf("sqlite path is required") }
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { return nil, err }
	db, err := sql.Open("sqlite", path)
	if err != nil { return nil, err }
	repo := &SQLiteRepository{db: db}
	if err := repo.applySchema(); err != nil { _ = db.Close(); return nil, err }
	return repo, nil
}

func (r *SQLiteRepository) Close() error { return r.db.Close() }

func (r *SQLiteRepository) applySchema() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS gateway_owner (id TEXT PRIMARY KEY, created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS gateway_devices (id TEXT PRIMARY KEY, owner_id TEXT NOT NULL, label TEXT NOT NULL, credential_hash TEXT NOT NULL, created_at TEXT NOT NULL, last_seen_at TEXT NOT NULL, revoked_at TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE IF NOT EXISTS gateway_projects (id TEXT PRIMARY KEY, workspace_path TEXT NOT NULL, display_name TEXT NOT NULL, trusted INTEGER NOT NULL, sandbox_profile TEXT NOT NULL, active_worker_id TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, last_opened_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS gateway_workers (id TEXT PRIMARY KEY, project_id TEXT NOT NULL, state TEXT NOT NULL, pid INTEGER NOT NULL DEFAULT 0, resource_note TEXT NOT NULL DEFAULT '', started_at TEXT NOT NULL, last_used_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS gateway_sessions (id TEXT PRIMARY KEY, project_id TEXT NOT NULL, tastecode_session TEXT NOT NULL, created_at TEXT NOT NULL, last_used_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS gateway_audit (id TEXT PRIMARY KEY, type TEXT NOT NULL, actor_id TEXT NOT NULL, device_id TEXT NOT NULL DEFAULT '', project_id TEXT NOT NULL DEFAULT '', session_id TEXT NOT NULL DEFAULT '', target TEXT NOT NULL, result TEXT NOT NULL, request_id TEXT NOT NULL, details TEXT NOT NULL DEFAULT '{}', created_at TEXT NOT NULL)`,
	}
	for _, stmt := range stmts { if _, err := r.db.Exec(stmt); err != nil { return err } }
	return nil
}

func encodeTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
func decodeTime(s string) time.Time { t, _ := time.Parse(time.RFC3339Nano, s); return t }
func boolInt(v bool) int { if v { return 1 }; return 0 }

func (r *SQLiteRepository) SaveOwner(ctx context.Context, owner LocalUser) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO gateway_owner(id, created_at) VALUES(?, ?) ON CONFLICT(id) DO UPDATE SET created_at=excluded.created_at`, owner.ID, encodeTime(owner.CreatedAt))
	return err
}

func (r *SQLiteRepository) GetOwner(ctx context.Context) (LocalUser, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, created_at FROM gateway_owner ORDER BY created_at LIMIT 1`)
	var id, created string
	if err := row.Scan(&id, &created); err != nil { if err == sql.ErrNoRows { return LocalUser{}, false, nil }; return LocalUser{}, false, err }
	return LocalUser{ID: OwnerID(id), CreatedAt: decodeTime(created)}, true, nil
}

func (r *SQLiteRepository) SaveDevice(ctx context.Context, d PairedDevice) error {
	revoked := ""; if d.RevokedAt != nil { revoked = encodeTime(*d.RevokedAt) }
	_, err := r.db.ExecContext(ctx, `INSERT INTO gateway_devices(id, owner_id, label, credential_hash, created_at, last_seen_at, revoked_at) VALUES(?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET label=excluded.label, credential_hash=excluded.credential_hash, last_seen_at=excluded.last_seen_at, revoked_at=excluded.revoked_at`, d.ID, d.OwnerID, d.Label, d.CredentialHash, encodeTime(d.CreatedAt), encodeTime(d.LastSeenAt), revoked)
	return err
}

func (r *SQLiteRepository) GetDevice(ctx context.Context, id DeviceID) (PairedDevice, bool, error) { devices, err := r.ListDevices(ctx); if err != nil { return PairedDevice{}, false, err }; for _, d := range devices { if d.ID == id { return d, true, nil } }; return PairedDevice{}, false, nil }

func (r *SQLiteRepository) ListDevices(ctx context.Context) ([]PairedDevice, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, owner_id, label, credential_hash, created_at, last_seen_at, revoked_at FROM gateway_devices ORDER BY id`)
	if err != nil { return nil, err }
	defer rows.Close()
	out := []PairedDevice{}
	for rows.Next() {
		var id, owner, label, hash, created, lastSeen, revoked string
		if err := rows.Scan(&id, &owner, &label, &hash, &created, &lastSeen, &revoked); err != nil { return nil, err }
		var revokedAt *time.Time; if revoked != "" { t := decodeTime(revoked); revokedAt = &t }
		out = append(out, PairedDevice{ID: DeviceID(id), OwnerID: OwnerID(owner), Label: label, CredentialHash: hash, CreatedAt: decodeTime(created), LastSeenAt: decodeTime(lastSeen), RevokedAt: revokedAt})
	}
	return out, rows.Err()
}

func (r *SQLiteRepository) SaveProject(ctx context.Context, p Project) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO gateway_projects(id, workspace_path, display_name, trusted, sandbox_profile, active_worker_id, created_at, last_opened_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET workspace_path=excluded.workspace_path, display_name=excluded.display_name, trusted=excluded.trusted, sandbox_profile=excluded.sandbox_profile, active_worker_id=excluded.active_worker_id, last_opened_at=excluded.last_opened_at`, p.ID, p.WorkspacePath, p.DisplayName, boolInt(p.Trusted), p.SandboxProfile, p.ActiveWorkerID, encodeTime(p.CreatedAt), encodeTime(p.LastOpenedAt))
	return err
}

func (r *SQLiteRepository) GetProject(ctx context.Context, id ProjectID) (Project, bool, error) { projects, err := r.ListProjects(ctx); if err != nil { return Project{}, false, err }; for _, p := range projects { if p.ID == id { return p, true, nil } }; return Project{}, false, nil }

func (r *SQLiteRepository) ListProjects(ctx context.Context) ([]Project, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, workspace_path, display_name, trusted, sandbox_profile, active_worker_id, created_at, last_opened_at FROM gateway_projects ORDER BY id`)
	if err != nil { return nil, err }
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var id, workspace, name, profile, worker, created, opened string; var trusted int
		if err := rows.Scan(&id, &workspace, &name, &trusted, &profile, &worker, &created, &opened); err != nil { return nil, err }
		out = append(out, Project{ID: ProjectID(id), WorkspacePath: workspace, DisplayName: name, Trusted: trusted == 1, SandboxProfile: SandboxProfile(profile), ActiveWorkerID: WorkerID(worker), CreatedAt: decodeTime(created), LastOpenedAt: decodeTime(opened)})
	}
	return out, rows.Err()
}

func (r *SQLiteRepository) SaveWorker(ctx context.Context, w WorkerRecord) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO gateway_workers(id, project_id, state, pid, resource_note, started_at, last_used_at) VALUES(?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET state=excluded.state, pid=excluded.pid, resource_note=excluded.resource_note, last_used_at=excluded.last_used_at`, w.ID, w.ProjectID, w.State, w.PID, w.ResourceNote, encodeTime(w.StartedAt), encodeTime(w.LastUsedAt))
	return err
}

func (r *SQLiteRepository) GetWorker(ctx context.Context, id WorkerID) (WorkerRecord, bool, error) { workers, err := r.ListWorkers(ctx); if err != nil { return WorkerRecord{}, false, err }; for _, w := range workers { if w.ID == id { return w, true, nil } }; return WorkerRecord{}, false, nil }

func (r *SQLiteRepository) ListWorkers(ctx context.Context) ([]WorkerRecord, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, project_id, state, pid, resource_note, started_at, last_used_at FROM gateway_workers ORDER BY id`)
	if err != nil { return nil, err }
	defer rows.Close()
	out := []WorkerRecord{}
	for rows.Next() {
		var id, project, state, note, started, used string; var pid int
		if err := rows.Scan(&id, &project, &state, &pid, &note, &started, &used); err != nil { return nil, err }
		out = append(out, WorkerRecord{ID: WorkerID(id), ProjectID: ProjectID(project), State: WorkerState(state), PID: pid, ResourceNote: note, StartedAt: decodeTime(started), LastUsedAt: decodeTime(used)})
	}
	return out, rows.Err()
}

func (r *SQLiteRepository) SaveSession(ctx context.Context, s GatewaySession) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO gateway_sessions(id, project_id, tastecode_session, created_at, last_used_at) VALUES(?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET tastecode_session=excluded.tastecode_session, last_used_at=excluded.last_used_at`, s.ID, s.ProjectID, s.TasteCodeSession, encodeTime(s.CreatedAt), encodeTime(s.LastUsedAt))
	return err
}

func (r *SQLiteRepository) GetSession(ctx context.Context, id SessionID) (GatewaySession, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, project_id, tastecode_session, created_at, last_used_at FROM gateway_sessions WHERE id = ?`, id)
	var sid, project, tastecode, created, used string
	if err := row.Scan(&sid, &project, &tastecode, &created, &used); err != nil { if err == sql.ErrNoRows { return GatewaySession{}, false, nil }; return GatewaySession{}, false, err }
	return GatewaySession{ID: SessionID(sid), ProjectID: ProjectID(project), TasteCodeSession: tastecode, CreatedAt: decodeTime(created), LastUsedAt: decodeTime(used)}, true, nil
}

func (r *SQLiteRepository) ListSessions(ctx context.Context, projectID ProjectID) ([]GatewaySession, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, project_id, tastecode_session, created_at, last_used_at FROM gateway_sessions WHERE project_id = ? ORDER BY id`, projectID)
	if err != nil { return nil, err }
	defer rows.Close()
	out := []GatewaySession{}
	for rows.Next() { var id, project, tastecode, created, used string; if err := rows.Scan(&id, &project, &tastecode, &created, &used); err != nil { return nil, err }; out = append(out, GatewaySession{ID: SessionID(id), ProjectID: ProjectID(project), TasteCodeSession: tastecode, CreatedAt: decodeTime(created), LastUsedAt: decodeTime(used)}) }
	return out, rows.Err()
}

func (r *SQLiteRepository) InsertAuditEvent(ctx context.Context, e AuditEvent) error {
	details, _ := json.Marshal(e.Details)
	_, err := r.db.ExecContext(ctx, `INSERT INTO gateway_audit(id, type, actor_id, device_id, project_id, session_id, target, result, request_id, details, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, e.ID, e.Type, e.ActorID, e.DeviceID, e.ProjectID, e.SessionID, e.Target, e.Result, e.RequestID, string(details), encodeTime(e.CreatedAt))
	return err
}

func (r *SQLiteRepository) ListAuditEvents(ctx context.Context, limit int) ([]AuditEvent, error) {
	if limit <= 0 { limit = 50 }
	rows, err := r.db.QueryContext(ctx, `SELECT id, type, actor_id, device_id, project_id, session_id, target, result, request_id, details, created_at FROM gateway_audit ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil { return nil, err }
	defer rows.Close()
	out := []AuditEvent{}
	for rows.Next() {
		var id, typ, actor, device, project, session, target, result, req, detailsJSON, created string
		if err := rows.Scan(&id, &typ, &actor, &device, &project, &session, &target, &result, &req, &detailsJSON, &created); err != nil { return nil, err }
		details := map[string]any{}; _ = json.Unmarshal([]byte(detailsJSON), &details)
		out = append(out, AuditEvent{ID: id, Type: AuditEventType(typ), ActorID: OwnerID(actor), DeviceID: DeviceID(device), ProjectID: ProjectID(project), SessionID: SessionID(session), Target: target, Result: result, RequestID: req, Details: details, CreatedAt: decodeTime(created)})
	}
	return out, rows.Err()
}

func (r *SQLiteRepository) DeleteAuditEventsBefore(ctx context.Context, cutoff string) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM gateway_audit WHERE created_at < ?`, cutoff)
	if err != nil { return 0, err }
	return res.RowsAffected()
}
```

- [ ] **Step 4: Run the SQLite repository test and full gateway package tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run TestSQLiteRepositoryPersistsOwnerDeviceProjectWorkerAudit -count=1
go test ./internal/gateway -count=1
```

Expected: PASS for both commands.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/gateway/sqlite_store.go internal/gateway/sqlite_store_test.go
git commit -m "feat: add gateway sqlite repository"
```

---

### Task 8: HTTP gateway server with health, pairing, projects, and audit endpoints

**Files:**
- Create: `internal/gateway/server.go`
- Create: `internal/gateway/sse.go`
- Test: `internal/gateway/server_test.go`

- [ ] **Step 1: Write failing handler tests**

Create `internal/gateway/server_test.go`:

```go
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestServerHealthAndAuthenticatedProjectFlow(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	auth := NewAuthService(repo, func() time.Time { return now })
	owner, err := auth.BootstrapOwner(ctx)
	if err != nil { t.Fatalf("BootstrapOwner: %v", err) }
	pairing, err := auth.StartPairing(ctx, owner.ID, "test")
	if err != nil { t.Fatalf("StartPairing: %v", err) }
	credential, _, err := auth.CompletePairing(ctx, pairing.PairingID, pairing.Code)
	if err != nil { t.Fatalf("CompletePairing: %v", err) }

	server := NewServer(ServerConfig{
		Repository: repo,
		Auth: auth,
		Audit: NewAuditService(repo, func() time.Time { return now }, 7*24*time.Hour),
		Projects: NewProjectService(repo, func() time.Time { return now }),
		Workers: NewWorkerManager(repo, func() time.Time { return now }),
		Sandbox: NewDefaultSandboxAdapter(),
		BindAddress: "0.0.0.0:8766",
		Version: "test-version",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/gateway/health", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d body=%s", rec.Code, rec.Body.String())
	}

	body := bytes.NewBufferString(`{"workspace_path":"` + t.TempDir() + `","display_name":"Demo"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/gateway/projects", body)
	req.Header.Set("Authorization", "Bearer "+credential)
	rec = httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("project status = %d body=%s", rec.Code, rec.Body.String())
	}
	var project Project
	if err := json.Unmarshal(rec.Body.Bytes(), &project); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	if project.ID == "" || project.ActiveWorkerID == "" {
		t.Fatalf("project missing id or worker: %#v", project)
	}
}

func TestServerRejectsUnauthenticatedProjectCreate(t *testing.T) {
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	server := NewServer(ServerConfig{Repository: repo, Auth: NewAuthService(repo, func() time.Time { return now }), Audit: NewAuditService(repo, func() time.Time { return now }, 7*24*time.Hour), Projects: NewProjectService(repo, func() time.Time { return now }), Workers: NewWorkerManager(repo, func() time.Time { return now }), Sandbox: NewDefaultSandboxAdapter()})

	req := httptest.NewRequest(http.MethodPost, "/api/gateway/projects", bytes.NewBufferString(`{"workspace_path":"/tmp","display_name":"Demo"}`))
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}
```

- [ ] **Step 2: Run handler tests to verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestServerHealthAndAuthenticatedProjectFlow|TestServerRejectsUnauthenticatedProjectCreate' -count=1
```

Expected: FAIL because `NewServer` and `ServerConfig` do not exist.

- [ ] **Step 3: Add HTTP server**

Create `internal/gateway/server.go`:

```go
package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

type ServerConfig struct {
	Repository  Repository
	Auth        *AuthService
	Audit       *AuditService
	Projects    *ProjectService
	Workers     *WorkerManager
	Sandbox     SandboxAdapter
	BindAddress string
	Version     string
}

type Server struct { cfg ServerConfig }

func NewServer(cfg ServerConfig) *Server { return &Server{cfg: cfg} }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/gateway/health":
		s.handleHealth(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/api/gateway/projects":
		s.withAuth(w, r, s.handleCreateProject)
	case r.Method == http.MethodGet && r.URL.Path == "/api/gateway/audit":
		s.withAuth(w, r, s.handleAudit)
	default:
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	status := map[string]any{"status": "ok", "version": s.cfg.Version, "bind_address": s.cfg.BindAddress}
	if s.cfg.Sandbox != nil { status["sandbox"] = s.cfg.Sandbox.Status() }
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) withAuth(w http.ResponseWriter, r *http.Request, next func(http.ResponseWriter, *http.Request, PairedDevice)) {
	credential := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	device, ok, err := s.cfg.Auth.ValidateCredential(r.Context(), credential)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "auth_failed", Message: "credential validation failed", RequestID: requestID(r)})
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, GatewayError{Code: "unauthenticated", Message: "pair a device before using this endpoint", RequestID: requestID(r), Details: map[string]any{"auth": "required"}})
		return
	}
	next(w, r, device)
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request, device PairedDevice) {
	var input struct { WorkspacePath string `json:"workspace_path"`; DisplayName string `json:"display_name"` }
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_json", Message: "request body must be valid JSON", RequestID: requestID(r)})
		return
	}
	project, err := s.cfg.Projects.OpenProject(r.Context(), input.WorkspacePath, input.DisplayName)
	if err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "project_open_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	worker, err := s.cfg.Workers.EnsureWorker(r.Context(), project.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "worker_start_failed", Message: "project worker could not start", RequestID: requestID(r)})
		return
	}
	project.ActiveWorkerID = worker.ID
	_ = s.cfg.Repository.SaveProject(r.Context(), project)
	_, _ = s.cfg.Audit.Record(r.Context(), AuditEvent{Type: AuditProjectOpened, ActorID: device.OwnerID, DeviceID: device.ID, ProjectID: project.ID, Target: project.WorkspacePath, Result: "success", RequestID: requestID(r)})
	writeJSON(w, http.StatusCreated, project)
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	events, err := s.cfg.Audit.ListRecent(r.Context(), 100)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "audit_list_failed", Message: "audit events could not be loaded", RequestID: requestID(r)})
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err GatewayError) { writeJSON(w, status, err) }
func requestID(r *http.Request) string { if v := r.Header.Get("X-Request-ID"); v != "" { return v }; return "req-" + randomToken(6) }
func contextWithDevice(ctx context.Context, device PairedDevice) context.Context { return context.WithValue(ctx, deviceContextKey{}, device) }
type deviceContextKey struct{}
```

Create `internal/gateway/sse.go`:

```go
package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type SSEEvent struct {
	Event string `json:"event"`
	Data  any    `json:"data"`
}

func WriteSSE(w http.ResponseWriter, event string, data any) error {
	w.Header().Set("Content-Type", "text/event-stream")
	payload, err := json.Marshal(data)
	if err != nil { return err }
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload)
	if flusher, ok := w.(http.Flusher); ok { flusher.Flush() }
	return err
}
```

- [ ] **Step 4: Run handler tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestServerHealthAndAuthenticatedProjectFlow|TestServerRejectsUnauthenticatedProjectCreate' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/gateway/server.go internal/gateway/sse.go internal/gateway/server_test.go
git commit -m "feat: add gateway http server foundation"
```

---

### Task 9: CLI entry point for the gateway server

**Files:**
- Modify: `cmd/tastecode/main.go`
- Test: `cmd/tastecode/main_test.go`
- Inspect: `internal/cli/help.go`
- Inspect: `internal/cli/args.go`

- [ ] **Step 1: Locate current command parsing**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
rg -n "web|Serve\(|os.Args|Parse" cmd/tastecode/main.go internal/cli/args.go internal/cli/help.go
```

Expected: output shows the existing command dispatch path for `web` and one-shot/interactive modes.

- [ ] **Step 2: Write a failing CLI test**

Add a test to `cmd/tastecode/main_test.go` near existing command/argument tests:

```go
func TestGatewayCommandRecognized(t *testing.T) {
	args := []string{"tastecode", "gateway", "--addr", "127.0.0.1:0"}
	mode, addr := classifyGatewayCommandForTest(args)
	if mode != "gateway" {
		t.Fatalf("mode = %q", mode)
	}
	if addr != "127.0.0.1:0" {
		t.Fatalf("addr = %q", addr)
	}
}
```

Add this test using the existing helper style in `cmd/tastecode/main_test.go`. The assertion must prove that `gateway --addr 127.0.0.1:0` is recognized separately from `web`.

- [ ] **Step 3: Run the failing CLI test**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./cmd/tastecode -run TestGatewayCommandRecognized -count=1
```

Expected: FAIL because the helper or command recognition does not exist.

- [ ] **Step 4: Wire the gateway command minimally**

Modify `cmd/tastecode/main.go` to import the gateway package:

```go
import gatewaypkg "github.com/autobytaste-lab/tastecode-go/internal/gateway"
```

Add a small testable classifier near existing argument helpers:

```go
func classifyGatewayCommandForTest(args []string) (string, string) {
	if len(args) < 2 || args[1] != "gateway" {
		return "", ""
	}
	addr := "0.0.0.0:8766"
	for i := 2; i+1 < len(args); i++ {
		if args[i] == "--addr" {
			addr = args[i+1]
		}
	}
	return "gateway", addr
}
```

In the real main dispatch, before falling through to normal interactive/one-shot behavior, add:

```go
if mode, addr := classifyGatewayCommandForTest(os.Args); mode == "gateway" {
	if err := runGatewayServer(context.Background(), addr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return
}
```

Add the runner in `cmd/tastecode/main.go`:

```go
func runGatewayServer(ctx context.Context, addr string) error {
	cwd, err := os.Getwd()
	if err != nil { return err }
	storePath := filepath.Join(cwd, ".tastecode", "gateway.sqlite")
	repo, err := gatewaypkg.OpenSQLiteRepository(storePath)
	if err != nil { return err }
	defer repo.Close()
	auth := gatewaypkg.NewAuthService(repo, time.Now)
	if _, err := auth.BootstrapOwner(ctx); err != nil { return err }
	server := gatewaypkg.NewServer(gatewaypkg.ServerConfig{
		Repository: repo,
		Auth: auth,
		Audit: gatewaypkg.NewAuditService(repo, time.Now, 7*24*time.Hour),
		Projects: gatewaypkg.NewProjectService(repo, time.Now),
		Workers: gatewaypkg.NewWorkerManager(repo, time.Now),
		Sandbox: gatewaypkg.NewDefaultSandboxAdapter(),
		BindAddress: addr,
		Version: version,
	})
	httpServer := &http.Server{Addr: addr, Handler: server, ReadHeaderTimeout: 5 * time.Second}
	go func() { <-ctx.Done(); _ = httpServer.Shutdown(context.Background()) }()
	fmt.Printf("TasteCode gateway\n  URL http://%s/api/gateway/health\n", addr)
	return httpServer.ListenAndServe()
}
```

Use the existing version variable or function from `cmd/tastecode/main.go` for the `Version` field. The final imports must include `context`, `fmt`, `net/http`, `os`, `path/filepath`, and `time` exactly once.

- [ ] **Step 5: Run CLI and package tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./cmd/tastecode -run TestGatewayCommandRecognized -count=1
go test ./internal/gateway -count=1
go test ./cmd/tastecode ./internal/gateway -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add cmd/tastecode/main.go cmd/tastecode/main_test.go internal/cli/help.go internal/cli/args.go
git commit -m "feat: wire local gateway command"
```

---

### Task 10: README smoke test documentation

**Files:**
- Modify: `README.md`
- Test: command smoke check only

- [ ] **Step 1: Add gateway documentation**

Append this section to `README.md` near the Web UI quick-start section:

```markdown
## Local-first API gateway

The local-first gateway exposes a LAN-capable API boundary for paired devices and project-scoped runtime workers.

```sh
# Start the local gateway on the LAN-oriented default port.
go run ./cmd/tastecode gateway --addr 0.0.0.0:8766

# Check health from the same machine.
curl http://127.0.0.1:8766/api/gateway/health
```

V1 uses one local owner, paired-device credentials, project-scoped workers, SQLite persistence under `.tastecode/gateway.sqlite`, and short-retention audit logs. Keep the gateway on trusted networks. Do not expose it directly to the public internet.
```

- [ ] **Step 2: Run formatting and tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
gofmt -w internal/gateway/*.go cmd/tastecode/main.go cmd/tastecode/main_test.go
go test ./internal/gateway ./cmd/tastecode -count=1
```

Expected: PASS.

- [ ] **Step 3: Run full Go tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./...
```

Expected: PASS. When an existing unrelated test fails, capture the failing package and output in the task handoff before continuing.

- [ ] **Step 4: Commit docs and formatting**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add README.md internal/gateway cmd/tastecode/main.go cmd/tastecode/main_test.go
git commit -m "docs: document local gateway smoke test"
```

---

## Final verification

- [ ] Run package tests:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -count=1
```

Expected: PASS.

- [ ] Run command tests:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./cmd/tastecode -count=1
```

Expected: PASS.

- [ ] Run full test suite:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./...
```

Expected: PASS or documented unrelated failures.

- [ ] Confirm git history is task-sized:

```bash
cd /Users/dev/autobytaste/taste-code/go
git log --oneline -10
```

Expected: commits include the gateway domain, repository, auth, audit, project, worker/sandbox, SQLite, HTTP server, CLI wiring, and docs changes.

## Self-review notes

Spec coverage:

- Gateway package boundary: Tasks 1, 8, 9.
- Single owner and device pairing: Task 3.
- Full-owner paired device access: Task 8 auth middleware routes authenticated devices to owner-scoped actions.
- Project/workspace boundary and path scoping: Task 5.
- One worker per active project: Task 6.
- macOS-first sandbox/degraded adapter: Task 6.
- SQLite-backed cloud-ready repositories: Tasks 2 and 7.
- Audit events and redaction: Task 4 and Task 8.
- REST endpoints and SSE helper: Task 8.
- CLI/server entry path and docs: Tasks 9 and 10.

Known v1 boundary:

- The plan establishes the gateway foundation and first endpoints. Session runtime streaming, file APIs, and tool APIs should be planned as follow-up implementation plans using this foundation once Task 10 is complete and reviewed.
