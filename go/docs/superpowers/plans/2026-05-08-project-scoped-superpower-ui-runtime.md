# Project-Scoped AutoByTaste UI Runtime Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build project-scoped AutoByTaste workflow control across the Go gateway/runtime and Flutter UI, including validated milestones, authenticated REST/SSE APIs, and a persistent right-side AutoByTaste panel.

**Architecture:** Add a focused gateway `AutoByTasteervice` with bundled-only workflow catalog, project-scoped repository storage, validation, audit, and SSE fan-out. Expose authenticated project endpoints from `internal/gateway.Server`, then add Flutter models/API methods and a right-side panel that renders state and sends validated actions. Keep v1 bundled-only and use existing `runtime.AutoByTastetate` concepts without allowing external plugins to enforce gates.

**Tech Stack:** Go 1.24, `net/http`, `httptest`, existing `internal/gateway` repository/audit/auth patterns, existing `internal/runtime.AutoByTastetate`, Flutter/Dart, `http`, existing TasteCode UI part-file structure.

---

## Scope check

The approved spec covers one coherent slice: project-scoped AutoByTaste workflow state, gateway APIs/events, and Flutter UI controls. It intentionally excludes full external plugin workflow enforcement, cloud sync, polling fallback, and broad runtime refactors. This plan keeps server and UI work in separate tasks while ensuring each task is testable.

## File structure

Create or modify these files:

### Go gateway/runtime files

- Modify `internal/gateway/types.go` — add AutoByTaste audit event type and gateway-facing AutoByTaste types if they are not kept in a dedicated file.
- Modify `internal/gateway/repository.go` — add `AutoByTasteRepository` to the composed repository and implement it for `MemoryRepository`.
- Modify `internal/gateway/sqlite_store.go` — add a `gateway_AutoByTaste_states` table and SQLite repository methods.
- Create `internal/gateway/AutoByTaste_catalog.go` — bundled workflow catalog, milestone order, prerequisite validation metadata.
- Create `internal/gateway/AutoByTaste_service.go` — project-scoped workflow service, validation, persistence, audit, and event publish/subscribe.
- Create `internal/gateway/AutoByTaste_service_test.go` — catalog/service validation tests.
- Modify `internal/gateway/server.go` — add AutoByTaste endpoints and handlers.
- Create `internal/gateway/server_AutoByTaste_test.go` — authenticated HTTP/SSE tests.

### Flutter UI files

- Modify `clients/flutter/tastecode_ui/lib/main.dart` — add `part 'src/components/AutoByTaste_panel.dart';`, app state, API calls, SSE subscription lifecycle, and panel selection in the right-side pane.
- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` — add AutoByTaste project models and `TasteCodeApi` methods.
- Create `clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart` — right-side AutoByTaste panel.
- Modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart` — add model/API helper tests.
- Create `clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart` — panel rendering/helper tests.

---

### Task 1: Gateway AutoByTaste model and repository

**Files:**
- Modify: `internal/gateway/types.go`
- Modify: `internal/gateway/repository.go`
- Modify: `internal/gateway/sqlite_store.go`
- Test: `internal/gateway/repository_test.go`
- Test: `internal/gateway/sqlite_store_test.go`

- [ ] **Step 1: Add failing memory repository test**

Append this test to `internal/gateway/repository_test.go`:

```go
func TestMemoryRepositorySavesProjectAutoByTastetate(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	state := AutoByTasteProjectState{
		ProjectID:    ProjectID("proj-1"),
		Active:       true,
		Skill:        "brainstorming",
		Status:       AutoByTastetatusActive,
		Blocked:      true,
		NextRequired: "context_explored",
		Milestones: map[string]bool{
			"context_explored": false,
		},
		UpdatedAt: time.Unix(1700000000, 0).UTC(),
	}

	if err := repo.SaveAutoByTastetate(ctx, state); err != nil {
		t.Fatalf("SaveAutoByTastetate: %v", err)
	}
	got, ok, err := repo.GetAutoByTastetate(ctx, ProjectID("proj-1"))
	if err != nil {
		t.Fatalf("GetAutoByTastetate: %v", err)
	}
	if !ok {
		t.Fatalf("expected state to be found")
	}
	if got.ProjectID != "proj-1" || got.Skill != "brainstorming" || !got.Blocked || got.NextRequired != "context_explored" {
		t.Fatalf("unexpected state: %#v", got)
	}
	if !got.UpdatedAt.Equal(state.UpdatedAt) {
		t.Fatalf("updated time mismatch: got %s want %s", got.UpdatedAt, state.UpdatedAt)
	}
}
```

- [ ] **Step 2: Add failing SQLite repository test**

Append this test to `internal/gateway/sqlite_store_test.go`:

```go
func TestSQLiteRepositorySavesProjectAutoByTastetate(t *testing.T) {
	ctx := context.Background()
	repo, err := OpenSQLiteRepository(filepath.Join(t.TempDir(), "gateway.db"))
	if err != nil {
		t.Fatalf("OpenSQLiteRepository: %v", err)
	}
	defer repo.Close()

	state := AutoByTasteProjectState{
		ProjectID:    ProjectID("proj-1"),
		Active:       true,
		Skill:        "brainstorming",
		SourceType:   AutoByTasteourceBundled,
		Gate:         AutoByTasteGateBrainstorming,
		Status:       AutoByTastetatusActive,
		Blocked:      true,
		NextRequired: "context_explored",
		Message:      "active",
		Milestones:   map[string]bool{"context_explored": false},
		UpdatedAt:    time.Unix(1700000000, 0).UTC(),
	}
	if err := repo.SaveAutoByTastetate(ctx, state); err != nil {
		t.Fatalf("SaveAutoByTastetate: %v", err)
	}
	got, ok, err := repo.GetAutoByTastetate(ctx, ProjectID("proj-1"))
	if err != nil {
		t.Fatalf("GetAutoByTastetate: %v", err)
	}
	if !ok || got.ProjectID != "proj-1" || got.Skill != "brainstorming" || got.Milestones["context_explored"] {
		t.Fatalf("unexpected state: found=%v state=%#v", ok, got)
	}
}
```

- [ ] **Step 3: Run repository tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'Test(MemoryRepository|SQLiteRepository)SavesProjectAutoByTastetate' -count=1
```

Expected: FAIL with undefined `AutoByTasteProjectState`, `SaveAutoByTastetate`, `GetAutoByTastetate`, and AutoByTaste constants.

- [ ] **Step 4: Add gateway AutoByTaste types**

Add to `internal/gateway/types.go` after `AuditEventType` constants and before model structs:

```go
const (
	AuditAutoByTasteAction AuditEventType = "AutoByTaste_action"
)

type AutoByTasteourceType string
type AutoByTasteGate string
type AutoByTastetatus string

const (
	AutoByTasteourceBundled AutoByTasteourceType = "bundled"

	AutoByTasteGateBrainstorming AutoByTasteGate = "brainstorming_hard_gate"

	AutoByTastetatusInactive           AutoByTastetatus = "inactive"
	AutoByTastetatusActive             AutoByTastetatus = "active"
	AutoByTastetatusAwaitingUserReview AutoByTastetatus = "awaiting_user_review"
	AutoByTastetatusCleared            AutoByTastetatus = "cleared"
)

type AutoByTasteProjectState struct {
	ProjectID      ProjectID             `json:"project_id"`
	Active         bool                  `json:"active"`
	Skill          string                `json:"skill,omitempty"`
	SourceType     AutoByTasteourceType  `json:"source_type,omitempty"`
	SourcePath     string                `json:"source_path,omitempty"`
	Gate           AutoByTasteGate        `json:"gate,omitempty"`
	Status         AutoByTastetatus      `json:"status"`
	Blocked        bool                  `json:"blocked"`
	Milestones     map[string]bool       `json:"milestones,omitempty"`
	NextRequired   string                `json:"next_required,omitempty"`
	SpecPath       string                `json:"spec_path,omitempty"`
	SpecCommit     string                `json:"spec_commit,omitempty"`
	Message        string                `json:"message,omitempty"`
	Available      []AutoByTasteAction    `json:"available_actions,omitempty"`
	UpdatedAt      time.Time             `json:"updated_at"`
	LastError      *AutoByTasteValidation `json:"last_error,omitempty"`
}

type AutoByTasteAction struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Skill       string `json:"skill,omitempty"`
	Description string `json:"description,omitempty"`
}

type AutoByTasteValidation struct {
	Code                 string   `json:"code"`
	Message              string   `json:"message"`
	Milestone            string   `json:"milestone,omitempty"`
	NextRequired         string   `json:"next_required,omitempty"`
	MissingPrerequisites []string `json:"missing_prerequisites,omitempty"`
}
```

- [ ] **Step 5: Add repository interface and memory implementation**

Modify `internal/gateway/repository.go`:

```go
type Repository interface {
	OwnerRepository
	DeviceRepository
	ProjectRepository
	WorkerRepository
	SessionRepository
	AuditRepository
	AutoByTasteRepository
}

type AutoByTasteRepository interface {
	SaveAutoByTastetate(context.Context, AutoByTasteProjectState) error
	GetAutoByTastetate(context.Context, ProjectID) (AutoByTasteProjectState, bool, error)
}
```

Add a `AutoByTaste` field to `MemoryRepository`:

```go
	AutoByTaste map[ProjectID]AutoByTasteProjectState
```

Initialize it in `NewMemoryRepository`:

```go
		AutoByTaste: map[ProjectID]AutoByTasteProjectState{},
```

Add these methods to `internal/gateway/repository.go`:

```go
func (r *MemoryRepository) SaveAutoByTastetate(_ context.Context, state AutoByTasteProjectState) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copy := state
	copy.Milestones = map[string]bool{}
	for key, value := range state.Milestones {
		copy.Milestones[key] = value
	}
	r.AutoByTaste[state.ProjectID] = copy
	return nil
}

func (r *MemoryRepository) GetAutoByTastetate(_ context.Context, id ProjectID) (AutoByTasteProjectState, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.AutoByTaste[id]
	if !ok {
		return AutoByTasteProjectState{}, false, nil
	}
	copy := state
	copy.Milestones = map[string]bool{}
	for key, value := range state.Milestones {
		copy.Milestones[key] = value
	}
	return copy, true, nil
}
```

- [ ] **Step 6: Add SQLite schema and repository implementation**

Modify `internal/gateway/sqlite_store.go` `applySchema` statement list to include:

```go
		`CREATE TABLE IF NOT EXISTS gateway_AutoByTaste_states (project_id TEXT PRIMARY KEY, state_json TEXT NOT NULL, updated_at TEXT NOT NULL)`,
```

Add these methods near the session/audit methods:

```go
func (r *SQLiteRepository) SaveAutoByTastetate(ctx context.Context, state AutoByTasteProjectState) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO gateway_AutoByTaste_states(project_id, state_json, updated_at) VALUES(?, ?, ?) ON CONFLICT(project_id) DO UPDATE SET state_json=excluded.state_json, updated_at=excluded.updated_at`, state.ProjectID, string(data), encodeTime(state.UpdatedAt))
	return err
}

func (r *SQLiteRepository) GetAutoByTastetate(ctx context.Context, projectID ProjectID) (AutoByTasteProjectState, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT state_json FROM gateway_AutoByTaste_states WHERE project_id = ?`, projectID)
	var raw string
	if err := row.Scan(&raw); err != nil {
		if err == sql.ErrNoRows {
			return AutoByTasteProjectState{}, false, nil
		}
		return AutoByTasteProjectState{}, false, err
	}
	var state AutoByTasteProjectState
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return AutoByTasteProjectState{}, false, err
	}
	return state, true, nil
}
```

- [ ] **Step 7: Run repository tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'Test(MemoryRepository|SQLiteRepository)SavesProjectAutoByTastetate' -count=1
```

Expected: PASS.

Commit:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/gateway/types.go /Users/dev/autobytaste/taste-code/go/internal/gateway/repository.go /Users/dev/autobytaste/taste-code/go/internal/gateway/sqlite_store.go /Users/dev/autobytaste/taste-code/go/internal/gateway/repository_test.go /Users/dev/autobytaste/taste-code/go/internal/gateway/sqlite_store_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: persist gateway AutoByTaste state"
```

---

### Task 2: Bundled AutoByTaste workflow catalog

**Files:**
- Create: `internal/gateway/AutoByTaste_catalog.go`
- Create: `internal/gateway/AutoByTaste_service_test.go`

- [ ] **Step 1: Write failing catalog tests**

Create `internal/gateway/AutoByTaste_service_test.go` with:

```go
package gateway

import (
	"context"
	"testing"
	"time"
)

func TestBundledAutoByTasteCatalogBrainstormingOrder(t *testing.T) {
	catalog := NewBundledAutoByTasteCatalog()
	workflow, ok := catalog.Workflow("brainstorming")
	if !ok {
		t.Fatalf("brainstorming workflow not found")
	}
	want := []string{"context_explored", "visual_companion_decided", "clarifying_questions_complete", "approaches_proposed", "design_approved", "spec_written", "spec_committed", "spec_self_reviewed", "user_review_approved", "writing_plans_ready"}
	if len(workflow.Milestones) != len(want) {
		t.Fatalf("milestone length = %d want %d", len(workflow.Milestones), len(want))
	}
	for i, milestone := range workflow.Milestones {
		if milestone.ID != want[i] {
			t.Fatalf("milestone[%d] = %q want %q", i, milestone.ID, want[i])
		}
	}
}

func TestBundledAutoByTasteCatalogRejectsUnknownSkill(t *testing.T) {
	catalog := NewBundledAutoByTasteCatalog()
	if _, ok := catalog.Workflow("external-demo"); ok {
		t.Fatalf("external workflow should not be supported in v1")
	}
}
```

- [ ] **Step 2: Run tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestBundledAutoByTasteCatalog' -count=1
```

Expected: FAIL with undefined `NewBundledAutoByTasteCatalog`.

- [ ] **Step 3: Implement the bundled catalog**

Create `internal/gateway/AutoByTaste_catalog.go`:

```go
package gateway

import "strings"

type AutoByTasteCatalog struct {
	workflows map[string]AutoByTasteWorkflow
	actions   []AutoByTasteAction
}

type AutoByTasteWorkflow struct {
	Skill       string
	SourceType  AutoByTasteourceType
	SourcePath  string
	Gate        AutoByTasteGate
	Milestones  []AutoByTasteMilestoneSpec
	Description string
}

type AutoByTasteMilestoneSpec struct {
	ID               string   `json:"id"`
	Label            string   `json:"label"`
	ArtifactEvidence bool     `json:"artifact_evidence"`
	Prerequisites    []string `json:"prerequisites,omitempty"`
}

func NewBundledAutoByTasteCatalog() *AutoByTasteCatalog {
	brainstorming := AutoByTasteWorkflow{
		Skill:       "brainstorming",
		SourceType:  AutoByTasteourceBundled,
		SourcePath:  "plugins/AutoByTaste/assets/skills/brainstorming/SKILL.md",
		Gate:        AutoByTasteGateBrainstorming,
		Description: "Refine an idea into an approved design before implementation.",
		Milestones: []AutoByTasteMilestoneSpec{
			{ID: "context_explored", Label: "Context explored"},
			{ID: "visual_companion_decided", Label: "Visual companion decided", Prerequisites: []string{"context_explored"}},
			{ID: "clarifying_questions_complete", Label: "Clarifying questions complete", Prerequisites: []string{"visual_companion_decided"}},
			{ID: "approaches_proposed", Label: "Approaches proposed", Prerequisites: []string{"clarifying_questions_complete"}},
			{ID: "design_approved", Label: "Design approved", Prerequisites: []string{"approaches_proposed"}},
			{ID: "spec_written", Label: "Spec written", ArtifactEvidence: true, Prerequisites: []string{"design_approved"}},
			{ID: "spec_committed", Label: "Spec committed", ArtifactEvidence: true, Prerequisites: []string{"spec_written"}},
			{ID: "spec_self_reviewed", Label: "Spec self-reviewed", ArtifactEvidence: true, Prerequisites: []string{"spec_committed"}},
			{ID: "user_review_approved", Label: "User review approved", Prerequisites: []string{"spec_written", "spec_committed", "spec_self_reviewed"}},
			{ID: "writing_plans_ready", Label: "Writing plans ready", Prerequisites: []string{"user_review_approved"}},
		},
	}
	return &AutoByTasteCatalog{
		workflows: map[string]AutoByTasteWorkflow{brainstorming.Skill: brainstorming},
		actions: []AutoByTasteAction{
			{ID: "start_brainstorming", Label: "Start brainstorming", Skill: "brainstorming", Description: brainstorming.Description},
			{ID: "run_writing_plans", Label: "Run writing-plans", Skill: "writing-plans", Description: "Create a detailed implementation plan after design approval."},
			{ID: "run_systematic_debugging", Label: "Run systematic-debugging", Skill: "systematic-debugging", Description: "Investigate an issue from symptoms to root cause."},
		},
	}
}

func (c *AutoByTasteCatalog) Workflow(skill string) (AutoByTasteWorkflow, bool) {
	if c == nil {
		return AutoByTasteWorkflow{}, false
	}
	workflow, ok := c.workflows[strings.TrimSpace(skill)]
	return workflow, ok
}

func (c *AutoByTasteCatalog) Actions() []AutoByTasteAction {
	if c == nil {
		return nil
	}
	out := make([]AutoByTasteAction, len(c.actions))
	copy(out, c.actions)
	return out
}

func (w AutoByTasteWorkflow) Milestone(id string) (AutoByTasteMilestoneSpec, bool) {
	for _, milestone := range w.Milestones {
		if milestone.ID == id {
			return milestone, true
		}
	}
	return AutoByTasteMilestoneSpec{}, false
}
```

- [ ] **Step 4: Run catalog tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestBundledAutoByTasteCatalog' -count=1
```

Expected: PASS.

Commit:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/gateway/AutoByTaste_catalog.go /Users/dev/autobytaste/taste-code/go/internal/gateway/AutoByTaste_service_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add bundled AutoByTaste workflow catalog"
```

---

### Task 3: AutoByTaste service validation and SSE fan-out

**Files:**
- Create: `internal/gateway/AutoByTaste_service.go`
- Modify: `internal/gateway/AutoByTaste_service_test.go`

- [ ] **Step 1: Add failing service tests**

Append to `internal/gateway/AutoByTaste_service_test.go`:

```go
func TestAutoByTasteerviceStartsBrainstormingPerProject(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1700000000, 0).UTC()
	repo := NewMemoryRepository()
	service := NewAutoByTasteervice(repo, NewBundledAutoByTasteCatalog(), NewAuditService(repo, func() time.Time { return now }, 0), func() time.Time { return now })
	state, err := service.StartProjectWorkflow(ctx, ProjectID("proj-1"), "brainstorming", "")
	if err != nil {
		t.Fatalf("StartProjectWorkflow: %v", err)
	}
	if !state.Active || state.Skill != "brainstorming" || state.Status != AutoByTastetatusActive || !state.Blocked || state.NextRequired != "context_explored" {
		t.Fatalf("unexpected state: %#v", state)
	}
	if state.Milestones["context_explored"] {
		t.Fatalf("first milestone should start incomplete")
	}
}

func TestAutoByTasteerviceRejectsOutOfOrderMilestone(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1700000000, 0).UTC()
	repo := NewMemoryRepository()
	service := NewAutoByTasteervice(repo, NewBundledAutoByTasteCatalog(), NewAuditService(repo, func() time.Time { return now }, 0), func() time.Time { return now })
	_, _ = service.StartProjectWorkflow(ctx, ProjectID("proj-1"), "brainstorming", "")
	_, err := service.RequestMilestone(ctx, ProjectID("proj-1"), AutoByTasteMilestoneRequest{Milestone: "design_approved"})
	if err == nil {
		t.Fatalf("expected validation error")
	}
	validation, ok := err.(AutoByTasteValidationError)
	if !ok {
		t.Fatalf("expected AutoByTasteValidationError, got %T", err)
	}
	if validation.Validation.Code != "AutoByTaste_milestone_blocked" || len(validation.Validation.MissingPrerequisites) == 0 {
		t.Fatalf("unexpected validation: %#v", validation.Validation)
	}
}

func TestAutoByTasteerviceRequiresEvidenceForSpecWritten(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1700000000, 0).UTC()
	repo := NewMemoryRepository()
	service := NewAutoByTasteervice(repo, NewBundledAutoByTasteCatalog(), nil, func() time.Time { return now })
	_, _ = service.StartProjectWorkflow(ctx, ProjectID("proj-1"), "brainstorming", "")
	for _, milestone := range []string{"context_explored", "visual_companion_decided", "clarifying_questions_complete", "approaches_proposed", "design_approved"} {
		if _, err := service.RequestMilestone(ctx, ProjectID("proj-1"), AutoByTasteMilestoneRequest{Milestone: milestone}); err != nil {
			t.Fatalf("RequestMilestone(%s): %v", milestone, err)
		}
	}
	_, err := service.RequestMilestone(ctx, ProjectID("proj-1"), AutoByTasteMilestoneRequest{Milestone: "spec_written"})
	if err == nil {
		t.Fatalf("expected evidence error")
	}
	validation := err.(AutoByTasteValidationError).Validation
	if validation.Code != "AutoByTaste_evidence_required" {
		t.Fatalf("code = %q", validation.Code)
	}
}

func TestAutoByTasteerviceApprovalClearsGateAndPublishesEvent(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1700000000, 0).UTC()
	repo := NewMemoryRepository()
	service := NewAutoByTasteervice(repo, NewBundledAutoByTasteCatalog(), nil, func() time.Time { return now })
	_, _ = service.StartProjectWorkflow(ctx, ProjectID("proj-1"), "brainstorming", "")
	events, cancel := service.SubscribeProject(ctx, ProjectID("proj-1"))
	defer cancel()
	for _, request := range []AutoByTasteMilestoneRequest{
		{Milestone: "context_explored"},
		{Milestone: "visual_companion_decided"},
		{Milestone: "clarifying_questions_complete"},
		{Milestone: "approaches_proposed"},
		{Milestone: "design_approved"},
		{Milestone: "spec_written", SpecPath: "docs/AutoByTaste/specs/demo-design.md"},
		{Milestone: "spec_committed", SpecCommit: "abcdef1"},
		{Milestone: "spec_self_reviewed", Note: "No placeholders, contradictions, ambiguity, or scope issues found."},
	} {
		if _, err := service.RequestMilestone(ctx, ProjectID("proj-1"), request); err != nil {
			t.Fatalf("RequestMilestone(%s): %v", request.Milestone, err)
		}
	}
	state, err := service.ApproveUserReview(ctx, ProjectID("proj-1"), "approved")
	if err != nil {
		t.Fatalf("ApproveUserReview: %v", err)
	}
	if state.Status != AutoByTastetatusCleared || state.Blocked || !state.Milestones["writing_plans_ready"] {
		t.Fatalf("unexpected approved state: %#v", state)
	}
	select {
	case event := <-events:
		if event.Type != "AutoByTaste_state_changed" || event.State.ProjectID != "proj-1" {
			t.Fatalf("unexpected event: %#v", event)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for AutoByTaste event")
	}
}
```

- [ ] **Step 2: Run tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestAutoByTasteervice' -count=1
```

Expected: FAIL with undefined `AutoByTasteervice`, request/event types, and validation error type.

- [ ] **Step 3: Implement service types and constructor**

Create `internal/gateway/AutoByTaste_service.go`:

```go
package gateway

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

type AutoByTasteMilestoneRequest struct {
	Milestone  string `json:"milestone"`
	Note       string `json:"note,omitempty"`
	SpecPath   string `json:"spec_path,omitempty"`
	SpecCommit string `json:"spec_commit,omitempty"`
}

type AutoByTasteRunRequest struct {
	Skill string `json:"skill"`
	Args  string `json:"args,omitempty"`
}

type AutoByTasteEvent struct {
	Type      string                 `json:"type"`
	ProjectID ProjectID              `json:"project_id"`
	State     AutoByTasteProjectState `json:"state"`
	CreatedAt time.Time              `json:"created_at"`
}

type AutoByTasteValidationError struct {
	Validation AutoByTasteValidation
}

func (e AutoByTasteValidationError) Error() string { return e.Validation.Message }

type AutoByTasteervice struct {
	mu          sync.Mutex
	repo        AutoByTasteRepository
	catalog     *AutoByTasteCatalog
	audit       *AuditService
	clock       Clock
	subscribers map[ProjectID]map[chan AutoByTasteEvent]struct{}
}

func NewAutoByTasteervice(repo AutoByTasteRepository, catalog *AutoByTasteCatalog, audit *AuditService, clock Clock) *AutoByTasteervice {
	if catalog == nil {
		catalog = NewBundledAutoByTasteCatalog()
	}
	if clock == nil {
		clock = time.Now
	}
	return &AutoByTasteervice{repo: repo, catalog: catalog, audit: audit, clock: clock, subscribers: map[ProjectID]map[chan AutoByTasteEvent]struct{}{}}
}
```

- [ ] **Step 4: Implement get/start/run methods**

Add to `internal/gateway/AutoByTaste_service.go`:

```go
func (s *AutoByTasteervice) GetProjectState(ctx context.Context, projectID ProjectID) (AutoByTasteProjectState, error) {
	state, ok, err := s.repo.GetAutoByTastetate(ctx, projectID)
	if err != nil {
		return AutoByTasteProjectState{}, err
	}
	if !ok {
		return AutoByTasteProjectState{ProjectID: projectID, Status: AutoByTastetatusInactive, Available: s.catalog.Actions(), UpdatedAt: s.clock().UTC()}, nil
	}
	state.Available = s.catalog.Actions()
	return state, nil
}

func (s *AutoByTasteervice) StartProjectWorkflow(ctx context.Context, projectID ProjectID, skill, args string) (AutoByTasteProjectState, error) {
	workflow, ok := s.catalog.Workflow(strings.TrimSpace(skill))
	if !ok {
		return AutoByTasteProjectState{}, AutoByTasteValidationError{Validation: AutoByTasteValidation{Code: "AutoByTaste_skill_unsupported", Message: "requested AutoByTaste skill is not bundled or supported in v1"}}
	}
	now := s.clock().UTC()
	milestones := map[string]bool{}
	for _, milestone := range workflow.Milestones {
		milestones[milestone.ID] = false
	}
	state := AutoByTasteProjectState{ProjectID: projectID, Active: true, Skill: workflow.Skill, SourceType: workflow.SourceType, SourcePath: workflow.SourcePath, Gate: workflow.Gate, Status: AutoByTastetatusActive, Blocked: true, Milestones: milestones, NextRequired: workflow.Milestones[0].ID, Message: "AutoByTaste brainstorming gate active; implementation is blocked until the spec is written, committed, self-reviewed, and approved.", Available: s.catalog.Actions(), UpdatedAt: now}
	if err := s.repo.SaveAutoByTastetate(ctx, state); err != nil {
		return AutoByTasteProjectState{}, err
	}
	s.recordAudit(ctx, projectID, "start", workflow.Skill, "success")
	s.publish(projectID, "AutoByTaste_state_changed", state)
	return state, nil
}

func (s *AutoByTasteervice) RunProjectSkill(ctx context.Context, projectID ProjectID, skill, args string) (AutoByTasteProjectState, error) {
	if strings.TrimSpace(skill) == "brainstorming" {
		return s.StartProjectWorkflow(ctx, projectID, skill, args)
	}
	for _, action := range s.catalog.Actions() {
		if action.Skill == strings.TrimSpace(skill) {
			state, err := s.GetProjectState(ctx, projectID)
			if err != nil {
				return AutoByTasteProjectState{}, err
			}
			s.recordAudit(ctx, projectID, "run", skill, "success")
			s.publish(projectID, "AutoByTaste_action_completed", state)
			return state, nil
		}
	}
	return AutoByTasteProjectState{}, AutoByTasteValidationError{Validation: AutoByTasteValidation{Code: "AutoByTaste_skill_unsupported", Message: "requested AutoByTaste skill is not bundled or supported in v1"}}
}
```

- [ ] **Step 5: Implement validation, milestone, approval, and events**

Add to `internal/gateway/AutoByTaste_service.go`:

```go
func (s *AutoByTasteervice) RequestMilestone(ctx context.Context, projectID ProjectID, req AutoByTasteMilestoneRequest) (AutoByTasteProjectState, error) {
	state, err := s.GetProjectState(ctx, projectID)
	if err != nil {
		return AutoByTasteProjectState{}, err
	}
	workflow, ok := s.catalog.Workflow(state.Skill)
	if !ok {
		return AutoByTasteProjectState{}, AutoByTasteValidationError{Validation: AutoByTasteValidation{Code: "AutoByTaste_skill_unsupported", Message: "no active bundled AutoByTaste workflow is available"}}
	}
	milestone, ok := workflow.Milestone(strings.TrimSpace(req.Milestone))
	if !ok {
		return AutoByTasteProjectState{}, AutoByTasteValidationError{Validation: AutoByTasteValidation{Code: "AutoByTaste_milestone_unknown", Message: "unknown AutoByTaste milestone", Milestone: req.Milestone, NextRequired: state.NextRequired}}
	}
	missing := missingPrerequisites(state, milestone.Prerequisites)
	if len(missing) > 0 {
		return AutoByTasteProjectState{}, AutoByTasteValidationError{Validation: AutoByTasteValidation{Code: "AutoByTaste_milestone_blocked", Message: "milestone prerequisites are not complete", Milestone: milestone.ID, NextRequired: state.NextRequired, MissingPrerequisites: missing}}
	}
	if milestone.ArtifactEvidence && !hasEvidence(milestone.ID, req) {
		return AutoByTasteProjectState{}, AutoByTasteValidationError{Validation: AutoByTasteValidation{Code: "AutoByTaste_evidence_required", Message: "this milestone requires spec path, commit hash, or self-review evidence", Milestone: milestone.ID, NextRequired: state.NextRequired}}
	}
	state.Milestones[milestone.ID] = true
	if req.SpecPath != "" {
		state.SpecPath = req.SpecPath
	}
	if req.SpecCommit != "" {
		state.SpecCommit = req.SpecCommit
	}
	state.UpdatedAt = s.clock().UTC()
	recomputeAutoByTastetate(&state, workflow)
	if err := s.repo.SaveAutoByTastetate(ctx, state); err != nil {
		return AutoByTasteProjectState{}, err
	}
	s.recordAudit(ctx, projectID, "milestone", milestone.ID, "success")
	s.publish(projectID, "AutoByTaste_state_changed", state)
	return state, nil
}

func (s *AutoByTasteervice) ApproveUserReview(ctx context.Context, projectID ProjectID, note string) (AutoByTasteProjectState, error) {
	return s.RequestMilestone(ctx, projectID, AutoByTasteMilestoneRequest{Milestone: "user_review_approved", Note: note})
}

func (s *AutoByTasteervice) SubscribeProject(ctx context.Context, projectID ProjectID) (<-chan AutoByTasteEvent, func()) {
	ch := make(chan AutoByTasteEvent, 8)
	s.mu.Lock()
	if s.subscribers[projectID] == nil {
		s.subscribers[projectID] = map[chan AutoByTasteEvent]struct{}{}
	}
	s.subscribers[projectID][ch] = struct{}{}
	s.mu.Unlock()
	var once sync.Once
	cancel := func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.subscribers[projectID], ch)
			s.mu.Unlock()
			close(ch)
		})
	}
	go func() { <-ctx.Done(); cancel() }()
	return ch, cancel
}

func (s *AutoByTasteervice) publish(projectID ProjectID, typ string, state AutoByTasteProjectState) {
	event := AutoByTasteEvent{Type: typ, ProjectID: projectID, State: state, CreatedAt: s.clock().UTC()}
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subscribers[projectID] {
		select {
		case ch <- event:
		default:
		}
	}
}

func (s *AutoByTasteervice) recordAudit(ctx context.Context, projectID ProjectID, action, target, result string) {
	if s.audit == nil {
		return
	}
	_, _ = s.audit.Record(ctx, AuditEvent{Type: AuditAutoByTasteAction, ProjectID: projectID, Target: target, Result: result, Details: map[string]any{"action": action}})
}

func missingPrerequisites(state AutoByTasteProjectState, prerequisites []string) []string {
	missing := []string{}
	for _, prerequisite := range prerequisites {
		if !state.Milestones[prerequisite] {
			missing = append(missing, prerequisite)
		}
	}
	return missing
}

func hasEvidence(milestone string, req AutoByTasteMilestoneRequest) bool {
	switch milestone {
	case "spec_written":
		return strings.HasPrefix(req.SpecPath, "docs/AutoByTaste/specs/") && strings.HasSuffix(req.SpecPath, "-design.md")
	case "spec_committed":
		return strings.TrimSpace(req.SpecCommit) != ""
	case "spec_self_reviewed":
		return strings.TrimSpace(req.Note) != ""
	default:
		return true
	}
}

func recomputeAutoByTastetate(state *AutoByTasteProjectState, workflow AutoByTasteWorkflow) {
	if state.Milestones["user_review_approved"] {
		state.Milestones["writing_plans_ready"] = true
		state.Status = AutoByTastetatusCleared
		state.Blocked = false
		state.NextRequired = "writing_plans_ready"
		state.Message = "AutoByTaste brainstorming gate cleared; writing-plans is allowed."
		return
	}
	if state.Milestones["spec_committed"] && state.Milestones["spec_self_reviewed"] {
		state.Status = AutoByTastetatusAwaitingUserReview
		state.Blocked = true
		state.NextRequired = "user_review_approved"
		state.Message = "Waiting for user review approval of the committed AutoByTaste spec."
		return
	}
	state.Status = AutoByTastetatusActive
	state.Blocked = true
	for _, milestone := range workflow.Milestones {
		if !state.Milestones[milestone.ID] {
			state.NextRequired = milestone.ID
			return
		}
	}
}

func (s AutoByTasteValidationError) GatewayError(requestID string) GatewayError {
	return GatewayError{Code: s.Validation.Code, Message: s.Validation.Message, RequestID: requestID, Details: map[string]any{"milestone": s.Validation.Milestone, "next_required": s.Validation.NextRequired, "missing_prerequisites": s.Validation.MissingPrerequisites}}
}

var _ = fmt.Sprintf
```

- [ ] **Step 6: Run service tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestAutoByTasteervice|TestBundledAutoByTasteCatalog' -count=1
```

Expected: PASS.

Commit:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/gateway/AutoByTaste_service.go /Users/dev/autobytaste/taste-code/go/internal/gateway/AutoByTaste_service_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add gateway AutoByTaste workflow service"
```

---

### Task 4: Authenticated gateway AutoByTaste endpoints

**Files:**
- Modify: `internal/gateway/server.go`
- Create: `internal/gateway/server_AutoByTaste_test.go`

- [ ] **Step 1: Add failing server endpoint tests**

Create `internal/gateway/server_AutoByTaste_test.go`:

```go
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newAutoByTasteerverFixture(t *testing.T) (*Server, string, Project) {
	t.Helper()
	ctx := context.Background()
	repo := NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	clock := func() time.Time { return now }
	auth := NewAuthService(repo, clock)
	owner, _ := auth.BootstrapOwner(ctx)
	pairing, _ := auth.StartPairing(ctx, owner.ID, "test")
	credential, _, _ := auth.CompletePairing(ctx, pairing.PairingID, pairing.Code)
	projects := NewProjectService(repo, clock)
	project, err := projects.OpenProject(ctx, t.TempDir(), "Demo")
	if err != nil {
		t.Fatalf("OpenProject: %v", err)
	}
	audit := NewAuditService(repo, clock, 0)
	server := NewServer(ServerConfig{Repository: repo, Auth: auth, Audit: audit, Projects: projects, Workers: NewWorkerManager(repo, clock), Sandbox: NewDefaultSandboxAdapter(), Runtime: NewMemoryRuntimeBridge(clock), AutoByTaste: NewAutoByTasteervice(repo, NewBundledAutoByTasteCatalog(), audit, clock)})
	return server, credential, project
}

func TestServerAutoByTastetartMilestoneAndApprove(t *testing.T) {
	server, credential, project := newAutoByTasteerverFixture(t)
	startReq := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/"+string(project.ID)+"/AutoByTaste/start", bytes.NewBufferString(`{"skill":"brainstorming"}`))
	startReq.Header.Set("Authorization", "Bearer "+credential)
	startRec := httptest.NewRecorder()
	server.ServeHTTP(startRec, startReq)
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d body=%s", startRec.Code, startRec.Body.String())
	}
	var state AutoByTasteProjectState
	if err := json.Unmarshal(startRec.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if state.Skill != "brainstorming" || state.NextRequired != "context_explored" {
		t.Fatalf("unexpected state: %#v", state)
	}

	badReq := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/"+string(project.ID)+"/AutoByTaste/milestones", bytes.NewBufferString(`{"milestone":"design_approved"}`))
	badReq.Header.Set("Authorization", "Bearer "+credential)
	badRec := httptest.NewRecorder()
	server.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusConflict {
		t.Fatalf("bad milestone status = %d body=%s", badRec.Code, badRec.Body.String())
	}
	if !strings.Contains(badRec.Body.String(), "AutoByTaste_milestone_blocked") {
		t.Fatalf("expected validation body, got %s", badRec.Body.String())
	}
}

func TestServerAutoByTasteEventsOnce(t *testing.T) {
	server, credential, project := newAutoByTasteerverFixture(t)
	req := httptest.NewRequest(http.MethodGet, "/api/gateway/projects/"+string(project.ID)+"/AutoByTaste/events?once=1", nil)
	req.Header.Set("Authorization", "Bearer "+credential)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("events status = %d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("content-type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "ready") {
		t.Fatalf("expected ready event, got %s", rec.Body.String())
	}
}
```

- [ ] **Step 2: Run tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run 'TestServerAutoByTaste' -count=1
```

Expected: FAIL with `ServerConfig.AutoByTaste` undefined and 404 endpoints.

- [ ] **Step 3: Wire service into server config and routing**

Modify `internal/gateway/server.go` `ServerConfig`:

```go
	AutoByTaste *AutoByTasteervice
```

Add routes in `ServeHTTP` before the default case:

```go
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/AutoByTaste"):
		s.withAuth(w, r, s.handleAutoByTastetate)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/AutoByTaste/start"):
		s.withAuth(w, r, s.handleAutoByTastetart)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/AutoByTaste/run"):
		s.withAuth(w, r, s.handleAutoByTasteRun)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/AutoByTaste/milestones"):
		s.withAuth(w, r, s.handleAutoByTasteMilestone)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/AutoByTaste/approve"):
		s.withAuth(w, r, s.handleAutoByTasteApprove)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/gateway/projects/") && strings.HasSuffix(r.URL.Path, "/AutoByTaste/events"):
		s.withAuth(w, r, s.handleAutoByTasteEvents)
```

- [ ] **Step 4: Add project path parsing and service guard**

Add to `internal/gateway/server.go`:

```go
func projectIDFromAutoByTastePath(path, suffix string) (ProjectID, bool) {
	trimmed := strings.TrimPrefix(path, "/api/gateway/projects/")
	trimmed = strings.TrimSuffix(trimmed, suffix)
	trimmed = strings.TrimSuffix(trimmed, "/")
	if trimmed == "" || strings.Contains(trimmed, "/") {
		return "", false
	}
	return ProjectID(trimmed), true
}

func (s *Server) requireAutoByTaste(w http.ResponseWriter, r *http.Request) (*AutoByTasteervice, bool) {
	if s.cfg.AutoByTaste == nil {
		writeError(w, http.StatusServiceUnavailable, GatewayError{Code: "AutoByTaste_not_configured", Message: "AutoByTaste service is not configured", RequestID: requestID(r)})
		return nil, false
	}
	return s.cfg.AutoByTaste, true
}

func (s *Server) ensureProjectExists(w http.ResponseWriter, r *http.Request, projectID ProjectID) bool {
	if _, found, err := s.cfg.Repository.GetProject(r.Context(), projectID); err != nil || !found {
		writeError(w, http.StatusNotFound, GatewayError{Code: "project_not_found", Message: "project not found", RequestID: requestID(r)})
		return false
	}
	return true
}
```

- [ ] **Step 5: Add AutoByTaste handlers**

Add to `internal/gateway/server.go`:

```go
func (s *Server) handleAutoByTastetate(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	projectID, ok := projectIDFromAutoByTastePath(r.URL.Path, "/AutoByTaste")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	service, ok := s.requireAutoByTaste(w, r)
	if !ok || !s.ensureProjectExists(w, r, projectID) {
		return
	}
	state, err := service.GetProjectState(r.Context(), projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, GatewayError{Code: "AutoByTaste_state_failed", Message: err.Error(), RequestID: requestID(r)})
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleAutoByTastetart(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	projectID, ok := projectIDFromAutoByTastePath(r.URL.Path, "/AutoByTaste/start")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	service, ok := s.requireAutoByTaste(w, r)
	if !ok || !s.ensureProjectExists(w, r, projectID) {
		return
	}
	var input AutoByTasteRunRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_json", Message: "request body must be valid JSON", RequestID: requestID(r)})
		return
	}
	state, err := service.StartProjectWorkflow(r.Context(), projectID, input.Skill, input.Args)
	if err != nil {
		s.writeAutoByTasteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, state)
}

func (s *Server) handleAutoByTasteRun(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	projectID, ok := projectIDFromAutoByTastePath(r.URL.Path, "/AutoByTaste/run")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	service, ok := s.requireAutoByTaste(w, r)
	if !ok || !s.ensureProjectExists(w, r, projectID) {
		return
	}
	var input AutoByTasteRunRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_json", Message: "request body must be valid JSON", RequestID: requestID(r)})
		return
	}
	state, err := service.RunProjectSkill(r.Context(), projectID, input.Skill, input.Args)
	if err != nil {
		s.writeAutoByTasteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleAutoByTasteMilestone(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	projectID, ok := projectIDFromAutoByTastePath(r.URL.Path, "/AutoByTaste/milestones")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	service, ok := s.requireAutoByTaste(w, r)
	if !ok || !s.ensureProjectExists(w, r, projectID) {
		return
	}
	var input AutoByTasteMilestoneRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, GatewayError{Code: "bad_json", Message: "request body must be valid JSON", RequestID: requestID(r)})
		return
	}
	state, err := service.RequestMilestone(r.Context(), projectID, input)
	if err != nil {
		s.writeAutoByTasteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleAutoByTasteApprove(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	projectID, ok := projectIDFromAutoByTastePath(r.URL.Path, "/AutoByTaste/approve")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	service, ok := s.requireAutoByTaste(w, r)
	if !ok || !s.ensureProjectExists(w, r, projectID) {
		return
	}
	var input struct{ Note string `json:"note"` }
	_ = json.NewDecoder(r.Body).Decode(&input)
	state, err := service.ApproveUserReview(r.Context(), projectID, input.Note)
	if err != nil {
		s.writeAutoByTasteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleAutoByTasteEvents(w http.ResponseWriter, r *http.Request, _ PairedDevice) {
	projectID, ok := projectIDFromAutoByTastePath(r.URL.Path, "/AutoByTaste/events")
	if !ok {
		writeError(w, http.StatusNotFound, GatewayError{Code: "not_found", Message: "endpoint not found", RequestID: requestID(r)})
		return
	}
	service, ok := s.requireAutoByTaste(w, r)
	if !ok || !s.ensureProjectExists(w, r, projectID) {
		return
	}
	if r.URL.Query().Get("once") == "1" {
		_ = WriteSSE(w, "ready", map[string]any{"project_id": projectID})
		return
	}
	events, cancel := service.SubscribeProject(r.Context(), projectID)
	defer cancel()
	for event := range events {
		if err := WriteSSE(w, event.Type, event); err != nil {
			return
		}
	}
}

func (s *Server) writeAutoByTasteError(w http.ResponseWriter, r *http.Request, err error) {
	if validation, ok := err.(AutoByTasteValidationError); ok {
		status := http.StatusConflict
		if validation.Validation.Code == "AutoByTaste_skill_unsupported" || validation.Validation.Code == "AutoByTaste_milestone_unknown" {
			status = http.StatusBadRequest
		}
		writeError(w, status, validation.GatewayError(requestID(r)))
		return
	}
	writeError(w, http.StatusInternalServerError, GatewayError{Code: "AutoByTaste_action_failed", Message: err.Error(), RequestID: requestID(r)})
}
```

- [ ] **Step 6: Run server tests and full gateway tests; commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -count=1
```

Expected: PASS.

Commit:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/internal/gateway/server.go /Users/dev/autobytaste/taste-code/go/internal/gateway/server_AutoByTaste_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: expose gateway AutoByTaste endpoints"
```

---

### Task 5: Wire AutoByTaste service into gateway startup

**Files:**
- Modify: `cmd/tastecode/main.go`
- Modify: `cmd/tastecode/main_test.go`

- [ ] **Step 1: Find existing gateway server construction**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
rg -n "NewServer\(|ServerConfig\{" cmd/tastecode internal/gateway
```

Expected: output includes the local gateway startup path in `cmd/tastecode/main.go` and tests that construct `gateway.ServerConfig`.

- [ ] **Step 2: Add failing startup/config test**

In the existing gateway startup test file, add or update a test to assert `ServerConfig.AutoByTaste` is non-nil. If there is no direct test seam, add this small helper to `cmd/tastecode/main.go` near the gateway setup:

```go
func newGatewayAutoByTasteervice(repo gateway.Repository, audit *gateway.AuditService, clock gateway.Clock) *gateway.AutoByTasteervice {
	return gateway.NewAutoByTasteervice(repo, gateway.NewBundledAutoByTasteCatalog(), audit, clock)
}
```

Then add to `cmd/tastecode/main_test.go`:

```go
func TestNewGatewayAutoByTasteervice(t *testing.T) {
	repo := gateway.NewMemoryRepository()
	now := time.Unix(1700000000, 0).UTC()
	audit := gateway.NewAuditService(repo, func() time.Time { return now }, 0)
	service := newGatewayAutoByTasteervice(repo, audit, func() time.Time { return now })
	if service == nil {
		t.Fatalf("expected AutoByTaste service")
	}
}
```

- [ ] **Step 3: Run startup test and verify failure if helper is missing**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./cmd/tastecode -run TestNewGatewayAutoByTasteervice -count=1
```

Expected: FAIL if the helper is not yet present or imports are missing.

- [ ] **Step 4: Wire service into the real gateway config**

In `cmd/tastecode/main.go`, where `gateway.NewServer(gateway.ServerConfig{...})` is called, create the service after repository and audit creation:

```go
AutoByTaste := newGatewayAutoByTasteervice(repo, audit, clock)
```

Set the config field:

```go
AutoByTaste: AutoByTaste,
```

Ensure tests import `time` and `github.com/autobytaste-lab/tastecode-go/internal/gateway` if needed.

- [ ] **Step 5: Run command tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./cmd/tastecode -count=1
go test ./internal/gateway -count=1
```

Expected: PASS.

Commit:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/cmd/tastecode/main.go /Users/dev/autobytaste/taste-code/go/cmd/tastecode/main_test.go
git -C /Users/dev/autobytaste/taste-code commit -m "feat: wire AutoByTaste service into gateway startup"
```

---

### Task 6: Flutter AutoByTaste models and API methods

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add failing Dart model tests**

Append to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('ProjectAutoByTastetate parses status, milestones, actions, and validation', () {
  final state = ProjectAutoByTastetate.fromJson({
    'project_id': 'proj-1',
    'active': true,
    'skill': 'brainstorming',
    'status': 'active',
    'blocked': true,
    'next_required': 'context_explored',
    'milestones': {'context_explored': false},
    'available_actions': [
      {'id': 'start_brainstorming', 'label': 'Start brainstorming', 'skill': 'brainstorming'}
    ],
    'last_error': {
      'code': 'AutoByTaste_milestone_blocked',
      'message': 'blocked',
      'missing_prerequisites': ['context_explored']
    }
  });

  expect(state.projectId, 'proj-1');
  expect(state.active, isTrue);
  expect(state.skill, 'brainstorming');
  expect(state.milestones['context_explored'], isFalse);
  expect(state.availableActions.single.id, 'start_brainstorming');
  expect(state.lastError!.missingPrerequisites, ['context_explored']);
});

test('ProjectAutoByTastetate helpers expose badges and enabled milestones', () {
  final state = ProjectAutoByTastetate.fromJson({
    'project_id': 'proj-1',
    'active': true,
    'skill': 'brainstorming',
    'status': 'awaiting_user_review',
    'blocked': true,
    'next_required': 'user_review_approved',
    'milestones': {'spec_written': true, 'spec_committed': true, 'spec_self_reviewed': true}
  });

  expect(AutoByTastetatusLabel(state.status), 'Awaiting review');
  expect(canRequestAutoByTasteMilestone(state, 'user_review_approved'), isTrue);
  expect(canRequestAutoByTasteMilestone(state, 'design_approved'), isFalse);
});
```

- [ ] **Step 2: Run tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name ProjectAutoByTastetate
```

Expected: FAIL with undefined `ProjectAutoByTastetate` and helpers.

- [ ] **Step 3: Add Dart models and helpers**

Add to `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` near `RuntimeAutoByTastetatus`:

```dart
class ProjectAutoByTastetate {
  const ProjectAutoByTastetate({
    required this.projectId,
    required this.active,
    required this.skill,
    required this.status,
    required this.blocked,
    required this.nextRequired,
    required this.milestones,
    required this.availableActions,
    this.specPath = '',
    this.specCommit = '',
    this.message = '',
    this.lastError,
  });

  const ProjectAutoByTastetate.inactive()
      : projectId = '',
        active = false,
        skill = '',
        status = 'inactive',
        blocked = false,
        nextRequired = '',
        milestones = const {},
        availableActions = const [],
        specPath = '',
        specCommit = '',
        message = '',
        lastError = null;

  factory ProjectAutoByTastetate.fromJson(Object? json) {
    final data = _jsonMap(json);
    return ProjectAutoByTastetate(
      projectId: _string(data['project_id']),
      active: data['active'] == true,
      skill: _string(data['skill']),
      status: _string(data['status']).isEmpty ? 'inactive' : _string(data['status']),
      blocked: data['blocked'] == true,
      nextRequired: _string(data['next_required']),
      milestones: {
        for (final entry in _jsonMap(data['milestones']).entries)
          entry.key: entry.value == true,
      },
      availableActions: _list(data['available_actions'])
          .map((item) => AutoByTasteActionItem.fromJson(item))
          .toList(),
      specPath: _string(data['spec_path']),
      specCommit: _string(data['spec_commit']),
      message: _string(data['message']),
      lastError: data['last_error'] == null
          ? null
          : AutoByTasteValidationError.fromJson(data['last_error']),
    );
  }

  final String projectId;
  final bool active;
  final String skill;
  final String status;
  final bool blocked;
  final String nextRequired;
  final Map<String, bool> milestones;
  final List<AutoByTasteActionItem> availableActions;
  final String specPath;
  final String specCommit;
  final String message;
  final AutoByTasteValidationError? lastError;
}

class AutoByTasteActionItem {
  const AutoByTasteActionItem({required this.id, required this.label, this.skill = '', this.description = ''});

  factory AutoByTasteActionItem.fromJson(Object? json) {
    final data = _jsonMap(json);
    return AutoByTasteActionItem(id: _string(data['id']), label: _string(data['label']), skill: _string(data['skill']), description: _string(data['description']));
  }

  final String id;
  final String label;
  final String skill;
  final String description;
}

class AutoByTasteValidationError {
  const AutoByTasteValidationError({required this.code, required this.message, this.milestone = '', this.nextRequired = '', this.missingPrerequisites = const []});

  factory AutoByTasteValidationError.fromJson(Object? json) {
    final data = _jsonMap(json);
    return AutoByTasteValidationError(
      code: _string(data['code']),
      message: _string(data['message']),
      milestone: _string(data['milestone']),
      nextRequired: _string(data['next_required']),
      missingPrerequisites: _list(data['missing_prerequisites']).map(_string).where((value) => value.isNotEmpty).toList(),
    );
  }

  final String code;
  final String message;
  final String milestone;
  final String nextRequired;
  final List<String> missingPrerequisites;
}

String AutoByTastetatusLabel(String status) {
  switch (status) {
    case 'active':
      return 'Active';
    case 'awaiting_user_review':
      return 'Awaiting review';
    case 'cleared':
      return 'Cleared';
    default:
      return 'Inactive';
  }
}

bool canRequestAutoByTasteMilestone(ProjectAutoByTastetate state, String milestone) {
  return state.nextRequired == milestone && !state.milestones.containsKey(milestone) || state.milestones[milestone] == false && state.nextRequired == milestone;
}
```

- [ ] **Step 4: Add API methods**

Add methods to `TasteCodeApi` in `runtime_models.dart`:

```dart
Future<ProjectAutoByTastetate> fetchProjectAutoByTaste(String projectId) async {
  final response = await _client.get(_uri('/api/gateway/projects/${Uri.encodeComponent(projectId)}/AutoByTaste'));
  if (response.statusCode != 200) {
    throw TasteCodeApiException(response.statusCode, response.body);
  }
  return ProjectAutoByTastetate.fromJson(jsonDecode(response.body));
}

Future<ProjectAutoByTastetate> startProjectAutoByTaste(String projectId, {String skill = 'brainstorming', String args = ''}) async {
  final response = await _client.post(
    _uri('/api/gateway/projects/${Uri.encodeComponent(projectId)}/AutoByTaste/start'),
    headers: {'Content-Type': 'application/json'},
    body: jsonEncode({'skill': skill, 'args': args}),
  );
  if (response.statusCode != 201) {
    throw TasteCodeApiException(response.statusCode, response.body);
  }
  return ProjectAutoByTastetate.fromJson(jsonDecode(response.body));
}

Future<ProjectAutoByTastetate> requestProjectAutoByTasteMilestone(String projectId, String milestone, {String note = '', String specPath = '', String specCommit = ''}) async {
  final response = await _client.post(
    _uri('/api/gateway/projects/${Uri.encodeComponent(projectId)}/AutoByTaste/milestones'),
    headers: {'Content-Type': 'application/json'},
    body: jsonEncode({'milestone': milestone, 'note': note, 'spec_path': specPath, 'spec_commit': specCommit}),
  );
  if (response.statusCode != 200) {
    throw TasteCodeApiException(response.statusCode, response.body);
  }
  return ProjectAutoByTastetate.fromJson(jsonDecode(response.body));
}

Future<ProjectAutoByTastetate> approveProjectAutoByTaste(String projectId, {String note = 'approved'}) async {
  final response = await _client.post(
    _uri('/api/gateway/projects/${Uri.encodeComponent(projectId)}/AutoByTaste/approve'),
    headers: {'Content-Type': 'application/json'},
    body: jsonEncode({'note': note}),
  );
  if (response.statusCode != 200) {
    throw TasteCodeApiException(response.statusCode, response.body);
  }
  return ProjectAutoByTastetate.fromJson(jsonDecode(response.body));
}
```

- [ ] **Step 5: Run Flutter model tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name ProjectAutoByTastetate
```

Expected: PASS.

Commit:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add flutter AutoByTaste api models"
```

---

### Task 7: Flutter right-side AutoByTaste panel

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart`
- Create: `clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart`

- [ ] **Step 1: Add failing panel widget test**

Create `clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart`:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('AutoByTaste panel renders status, milestone, and action', (tester) async {
    final state = ProjectAutoByTastetate.fromJson({
      'project_id': 'proj-1',
      'active': true,
      'skill': 'brainstorming',
      'status': 'active',
      'blocked': true,
      'next_required': 'context_explored',
      'milestones': {'context_explored': false},
      'available_actions': [
        {'id': 'start_brainstorming', 'label': 'Start brainstorming', 'skill': 'brainstorming'}
      ]
    });
    var requested = '';
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(
        body: AutoByTastePanel(
          state: state,
          connected: true,
          busy: false,
          onStart: () async {},
          onRequestMilestone: (milestone) async { requested = milestone; },
          onApprove: () async {},
          onRefresh: () async {},
        ),
      ),
    ));

    expect(find.text('AutoByTaste'), findsOneWidget);
    expect(find.text('brainstorming'), findsOneWidget);
    expect(find.text('Active'), findsOneWidget);
    expect(find.text('Context explored'), findsOneWidget);
    await tester.tap(find.text('Mark complete'));
    expect(requested, 'context_explored');
  });
}
```

- [ ] **Step 2: Run test and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/AutoByTaste_panel_test.dart
```

Expected: FAIL with missing `AutoByTastePanel`.

- [ ] **Step 3: Register the panel part file**

Add to `clients/flutter/tastecode_ui/lib/main.dart` part declarations:

```dart
part 'src/components/AutoByTaste_panel.dart';
```

- [ ] **Step 4: Create panel component**

Create `clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart`:

```dart
part of '../../main.dart';

class AutoByTastePanel extends StatelessWidget {
  const AutoByTastePanel({
    super.key,
    required this.state,
    required this.connected,
    required this.busy,
    required this.onStart,
    required this.onRequestMilestone,
    required this.onApprove,
    required this.onRefresh,
  });

  final ProjectAutoByTastetate state;
  final bool connected;
  final bool busy;
  final Future<void> Function() onStart;
  final Future<void> Function(String milestone) onRequestMilestone;
  final Future<void> Function() onApprove;
  final Future<void> Function() onRefresh;

  static const _milestoneLabels = <String, String>{
    'context_explored': 'Context explored',
    'visual_companion_decided': 'Visual companion decided',
    'clarifying_questions_complete': 'Clarifying questions complete',
    'approaches_proposed': 'Approaches proposed',
    'design_approved': 'Design approved',
    'spec_written': 'Spec written',
    'spec_committed': 'Spec committed',
    'spec_self_reviewed': 'Spec self-reviewed',
    'user_review_approved': 'User review approved',
    'writing_plans_ready': 'Writing plans ready',
  };

  @override
  Widget build(BuildContext context) {
    final milestones = state.milestones.keys.isEmpty
        ? _milestoneLabels.keys.toList()
        : _milestoneLabels.keys.where((key) => state.milestones.containsKey(key)).toList();
    return Container(
      color: _surface,
      child: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          Row(
            children: [
              const Icon(Icons.bolt, color: _blue, size: 18),
              const SizedBox(width: 8),
              const Expanded(child: Text('AutoByTaste', style: TextStyle(color: _text, fontSize: 16, fontWeight: FontWeight.w600))),
              IconButton(tooltip: 'Refresh', onPressed: busy ? null : () => unawaited(onRefresh()), icon: const Icon(Icons.refresh, color: _muted, size: 18)),
            ],
          ),
          const SizedBox(height: 12),
          _statusCard(),
          const SizedBox(height: 14),
          if (!state.active) _startCard() else _activeActions(),
          const SizedBox(height: 14),
          for (final milestone in milestones) _milestoneTile(milestone),
          if (state.specPath.trim().isNotEmpty || state.specCommit.trim().isNotEmpty) ...[
            const SizedBox(height: 14),
            _evidenceCard(),
          ],
          if (state.lastError != null) ...[
            const SizedBox(height: 14),
            _warningCard(state.lastError!),
          ],
          if (!connected) ...[
            const SizedBox(height: 14),
            const Text('Live updates disconnected. Use refresh to reload state.', style: TextStyle(color: _yellow, fontSize: 12)),
          ],
        ],
      ),
    );
  }

  Widget _statusCard() {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(color: _softGrey, borderRadius: BorderRadius.circular(12), border: Border.all(color: _line)),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(state.skill.isEmpty ? 'No active workflow' : state.skill, style: const TextStyle(color: _text, fontSize: 14)),
        const SizedBox(height: 6),
        Text(AutoByTastetatusLabel(state.status), style: TextStyle(color: state.status == 'cleared' ? _green : _blue, fontSize: 12)),
        if (state.nextRequired.isNotEmpty) ...[
          const SizedBox(height: 6),
          Text('Next: ${_milestoneLabels[state.nextRequired] ?? state.nextRequired}', style: const TextStyle(color: _muted, fontSize: 12)),
        ],
      ]),
    );
  }

  Widget _startCard() {
    return ElevatedButton.icon(onPressed: busy ? null : () => unawaited(onStart()), icon: const Icon(Icons.play_arrow), label: const Text('Start brainstorming'));
  }

  Widget _activeActions() {
    final canApprove = state.nextRequired == 'user_review_approved';
    return Row(children: [
      Expanded(child: OutlinedButton(onPressed: canApprove && !busy ? () => unawaited(onApprove()) : null, child: const Text('Approve review'))),
    ]);
  }

  Widget _milestoneTile(String milestone) {
    final done = state.milestones[milestone] == true;
    final enabled = canRequestAutoByTasteMilestone(state, milestone) && !busy;
    return ListTile(
      dense: true,
      contentPadding: EdgeInsets.zero,
      leading: Icon(done ? Icons.check_circle : Icons.radio_button_unchecked, color: done ? _green : _muted, size: 18),
      title: Text(_milestoneLabels[milestone] ?? milestone, style: const TextStyle(color: _text, fontSize: 13)),
      trailing: done ? null : TextButton(onPressed: enabled ? () => unawaited(onRequestMilestone(milestone)) : null, child: const Text('Mark complete')),
    );
  }

  Widget _evidenceCard() {
    return Text([if (state.specPath.isNotEmpty) 'Spec: ${state.specPath}', if (state.specCommit.isNotEmpty) 'Commit: ${state.specCommit}'].join('\n'), style: const TextStyle(color: _muted, fontSize: 12));
  }

  Widget _warningCard(AutoByTasteValidationError error) {
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(color: const Color(0x22ff6b8a), borderRadius: BorderRadius.circular(10), border: Border.all(color: _red)),
      child: Text(error.message, style: const TextStyle(color: _red, fontSize: 12)),
    );
  }
}
```

- [ ] **Step 5: Run panel test and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/AutoByTaste_panel_test.dart
```

Expected: PASS.

Commit:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/main.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add flutter AutoByTaste panel"
```

---

### Task 8: Integrate panel state, actions, and SSE into Flutter app

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] **Step 1: Add API SSE helper**

Add to `TasteCodeApi` in `runtime_models.dart`:

```dart
Stream<ProjectAutoByTastetate> streamProjectAutoByTaste(String projectId) async* {
  final client = _streamClientFactory();
  final request = http.Request('GET', _uri('/api/gateway/projects/${Uri.encodeComponent(projectId)}/AutoByTaste/events'));
  final response = await client.send(request);
  if (response.statusCode != 200) {
    client.close();
    throw TasteCodeApiException(response.statusCode, await response.stream.bytesToString());
  }
  try {
    var buffer = '';
    await for (final chunk in response.stream.transform(utf8.decoder)) {
      buffer += chunk;
      while (buffer.contains('\n\n')) {
        final index = buffer.indexOf('\n\n');
        final frame = buffer.substring(0, index);
        buffer = buffer.substring(index + 2);
        final dataLines = frame.split('\n').where((line) => line.startsWith('data:')).map((line) => line.substring(5).trim()).join('\n');
        if (dataLines.isEmpty) {
          continue;
        }
        final decoded = _jsonMap(jsonDecode(dataLines));
        if (decoded['state'] != null) {
          yield ProjectAutoByTastetate.fromJson(decoded['state']);
        }
      }
    }
  } finally {
    client.close();
  }
}
```

- [ ] **Step 2: Add app state fields**

In `_TasteCodeAppState` in `main.dart`, add fields near other runtime state:

```dart
ProjectAutoByTastetate _projectAutoByTaste = const ProjectAutoByTastetate.inactive();
StreamSubscription<ProjectAutoByTastetate>? _AutoByTasteubscription;
bool _AutoByTasteConnected = false;
bool _AutoByTasteBusy = false;
```

Dispose the subscription in `dispose()`:

```dart
_AutoByTasteubscription?.cancel();
```

- [ ] **Step 3: Add load/subscribe/action methods**

Add methods to `_TasteCodeAppState`:

```dart
Future<void> _loadProjectAutoByTaste() async {
  final projectID = _selectedGatewayProjectID();
  if (projectID.isEmpty) {
    return;
  }
  try {
    final state = await _api.fetchProjectAutoByTaste(projectID);
    if (!mounted) return;
    setState(() => _projectAutoByTaste = state);
    _subscribeProjectAutoByTaste(projectID);
  } catch (_) {
    if (!mounted) return;
    setState(() => _AutoByTasteConnected = false);
  }
}

void _subscribeProjectAutoByTaste(String projectID) {
  _AutoByTasteubscription?.cancel();
  _AutoByTasteubscription = _api.streamProjectAutoByTaste(projectID).listen((state) {
    if (!mounted) return;
    setState(() {
      _projectAutoByTaste = state;
      _AutoByTasteConnected = true;
    });
  }, onError: (_) {
    if (!mounted) return;
    setState(() => _AutoByTasteConnected = false);
  }, onDone: () {
    if (!mounted) return;
    setState(() => _AutoByTasteConnected = false);
  });
}

Future<void> _startProjectAutoByTaste() async {
  final projectID = _selectedGatewayProjectID();
  if (projectID.isEmpty) return;
  setState(() => _AutoByTasteBusy = true);
  try {
    final state = await _api.startProjectAutoByTaste(projectID);
    if (!mounted) return;
    setState(() => _projectAutoByTaste = state);
  } finally {
    if (mounted) setState(() => _AutoByTasteBusy = false);
  }
}

Future<void> _requestProjectAutoByTasteMilestone(String milestone) async {
  final projectID = _selectedGatewayProjectID();
  if (projectID.isEmpty) return;
  setState(() => _AutoByTasteBusy = true);
  try {
    final state = await _api.requestProjectAutoByTasteMilestone(projectID, milestone);
    if (!mounted) return;
    setState(() => _projectAutoByTaste = state);
  } catch (error) {
    _appendSystemMessage('AutoByTaste milestone was rejected: $error');
  } finally {
    if (mounted) setState(() => _AutoByTasteBusy = false);
  }
}

Future<void> _approveProjectAutoByTaste() async {
  final projectID = _selectedGatewayProjectID();
  if (projectID.isEmpty) return;
  setState(() => _AutoByTasteBusy = true);
  try {
    final state = await _api.approveProjectAutoByTaste(projectID);
    if (!mounted) return;
    setState(() => _projectAutoByTaste = state);
  } finally {
    if (mounted) setState(() => _AutoByTasteBusy = false);
  }
}
```

If `_selectedGatewayProjectID()` and `_appendSystemMessage()` do not exist, add minimal helpers:

```dart
String _selectedGatewayProjectID() {
  final workspace = _selectedChat?.workspacePath ?? _workspacePath;
  return normalizeWorkspacePath(workspace).hashCode.toString();
}

void _appendSystemMessage(String text) {
  final chat = _selectedChat;
  if (chat == null || text.trim().isEmpty) return;
  setState(() {
    chat.messages.add(ChatMessage.assistant(text.trim()));
  });
}
```

- [ ] **Step 4: Render AutoByTastePanel in the right-side pane**

In `_buildReviewPanel()` or the right-panel builder in `main.dart`, return `AutoByTastePanel` when AutoByTaste mode or active workflow is selected:

```dart
if (_uiMode == TasteCodeUIMode.AutoByTaste || _projectAutoByTaste.active) {
  return AutoByTastePanel(
    state: _projectAutoByTaste,
    connected: _AutoByTasteConnected,
    busy: _AutoByTasteBusy,
    onStart: _startProjectAutoByTaste,
    onRequestMilestone: _requestProjectAutoByTasteMilestone,
    onApprove: _approveProjectAutoByTaste,
    onRefresh: _loadProjectAutoByTaste,
  );
}
```

Call `_loadProjectAutoByTaste()` when the selected project/workspace changes and when toggling to AutoByTaste mode. Reuse existing `setState` locations for mode/project changes rather than adding a new global event bus.

- [ ] **Step 5: Run Flutter tests and commit**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: PASS.

Commit:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/main.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: wire AutoByTaste panel to project state"
```

---

### Task 9: Final verification and documentation

**Files:**
- Modify: `go/README.md`
- Modify: `clients/flutter/tastecode_ui/README.md` if it already documents modes/API setup.

- [ ] **Step 1: Add gateway AutoByTaste API smoke docs**

Add to `go/README.md` near gateway runtime API examples:

```markdown
### Project AutoByTaste workflow APIs

The local gateway exposes project-scoped AutoByTaste workflow state for paired devices.

```sh
# Fetch state
curl -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  http://127.0.0.1:8765/api/gateway/projects/$PROJECT_ID/AutoByTaste

# Start bundled brainstorming workflow
curl -X POST -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"skill":"brainstorming"}' \
  http://127.0.0.1:8765/api/gateway/projects/$PROJECT_ID/AutoByTaste/start

# Stream state changes
curl -N -H "Authorization: Bearer $TASTECODE_GATEWAY_TOKEN" \
  http://127.0.0.1:8765/api/gateway/projects/$PROJECT_ID/AutoByTaste/events
```
```

- [ ] **Step 2: Run all Go and Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./...
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

Expected: both commands PASS.

- [ ] **Step 3: Manual smoke test**

Run the gateway and Flutter app:

```bash
cd /Users/dev/autobytaste/taste-code/go
go run ./cmd/tastecode web --open
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter run -d macos --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765
```

Expected manual results:

- Pair/authenticate the UI if prompted.
- Open a project.
- Switch to AutoByTaste mode.
- Right panel shows AutoByTaste controls.
- Start brainstorming from the panel.
- Mark `context_explored` successfully.
- Try `design_approved` out of order in an API client and receive `AutoByTaste_milestone_blocked`.
- SSE updates the panel after accepted state changes.

- [ ] **Step 4: Commit docs and final verification**

Commit:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/README.md /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/README.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: document project AutoByTaste workflow APIs"
```

- [ ] **Step 5: Final status check**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short --branch
```

Expected: clean working tree except any intentional uncommitted local environment files.

---

## Self-review

### Spec coverage

- Project-scoped state: Tasks 1, 3, 4, 8.
- Bundled-only workflow catalog: Task 2.
- Validated milestone controls and artifact evidence: Task 3.
- Authenticated REST endpoints: Task 4.
- SSE live updates: Tasks 3, 4, 8.
- Flutter right-side panel: Tasks 6, 7, 8.
- Rejected milestone behavior: Tasks 3, 4, 8.
- Audit events: Tasks 3 and 4.
- Persistence: Task 1.
- Startup wiring: Task 5.
- Tests and smoke docs: Task 9.

### Placeholder scan

This plan intentionally contains no `TBD`, `TODO`, or “implement later” steps. Every task names files, commands, expected results, and concrete code snippets for the key behavior.

### Type consistency

The central names are consistent across tasks: `AutoByTasteProjectState`, `AutoByTasteervice`, `AutoByTasteCatalog`, `AutoByTasteMilestoneRequest`, `AutoByTasteValidationError`, and `ProjectAutoByTastetate`. Gateway JSON fields use snake_case and Flutter models parse those exact keys.
