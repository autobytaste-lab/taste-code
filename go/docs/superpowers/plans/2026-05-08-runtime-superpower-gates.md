# Runtime Superpower Gates Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add runtime-owned bundled Superpower workflow state, initially enforcing the `brainstorming` hard gate and exposing status to TUI, Web API, and Flutter.

**Architecture:** Add a focused `internal/runtime/superpower_state.go` policy/model unit, persist its state on `session.Session`, activate it from `/superpower run brainstorming`, and wrap tool/slash/assistant-flow preflight checks around the existing runtime and command paths. The bundled Python plugin remains responsible for loading skill content, but it returns richer metadata so Go can recognize gated skills.

**Tech Stack:** Go runtime and command tests, JSONL session persistence, plugin Python tool, Web API handlers, Flutter/Dart runtime models and widget tests.

---

## File structure

- Create `internal/runtime/superpower_state.go`: runtime model, milestone policy, gate activation, status rendering, block decisions, assistant-intent detection, and JSON-friendly structs.
- Create `internal/runtime/superpower_state_test.go`: unit tests for activation, milestones, policy clearing, block decisions, and assistant preflight.
- Modify `internal/session/session.go`: persist `Superpower *runtime-compatible state` through JSONL session metadata without creating an import cycle.
- Modify `internal/session/session_test.go`: JSONL save/load coverage for Superpower state.
- Modify `plugins/superpower/tools/superpower.py`: emit source/gate metadata for bundled skills and add `status` action support payload shape.
- Modify `internal/commands/slash_commands.go`: add `/superpower status`, activate runtime state on `run brainstorming`, normalize plugin errors, block slash implementation commands when gated.
- Modify `internal/commands/slash_commands_test.go`: command parsing, activation, status, conflict, and blocking tests.
- Modify `internal/runtime/tool_executor.go` and `internal/runtime/conversation.go`: runtime gate checks for tool calls and assistant text preflight.
- Modify `internal/runtime/conversation_test.go` and `internal/runtime/tool_executor_test.go`: blocked tool and assistant response tests.
- Modify `internal/webui/server.go` and `internal/webui/server_test.go`: include `superpower` status in session/status JSON and stream gate events.
- Modify `internal/tui/bubble_repl.go`, `internal/tui/status_bar.go`, and matching tests: display concise Superpower badge/status.
- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`: parse `superpower` status into a Dart model.
- Modify Flutter UI components that render runtime chrome/status, likely `clients/flutter/tastecode_ui/lib/main.dart` and/or `lib/src/components/conversation.dart`: show the active gate indicator and blocked messages.
- Modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart`: model parsing and state labels.

## Task 1: Runtime Superpower state model and policy

**Files:**
- Create: `internal/runtime/superpower_state.go`
- Create: `internal/runtime/superpower_state_test.go`

- [ ] **Step 1: Write failing tests for default, activation, milestones, and status**

Add `internal/runtime/superpower_state_test.go`:

```go
package runtime

import "testing"

func TestSuperpowerStateDefaultStatus(t *testing.T) {
	state := SuperpowerState{}
	if state.IsActive() {
		t.Fatalf("zero state should not be active")
	}
	status := state.PublicStatus()
	if status.Active || status.Blocked || status.Status != SuperpowerStatusInactive {
		t.Fatalf("unexpected zero status: %+v", status)
	}
}

func TestActivateBundledBrainstormingGate(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	if !state.IsActive() {
		t.Fatalf("brainstorming gate should be active")
	}
	if state.Skill != "brainstorming" {
		t.Fatalf("skill = %q", state.Skill)
	}
	if state.SourceType != SuperpowerSourceBundled {
		t.Fatalf("source type = %q", state.SourceType)
	}
	if state.Gate != SuperpowerGateBrainstorming {
		t.Fatalf("gate = %q", state.Gate)
	}
	if !state.Blocked {
		t.Fatalf("brainstorming should block implementation")
	}
	if state.NextRequired == "" {
		t.Fatalf("next required should be populated")
	}
}

func TestSuperpowerMilestonesClearBrainstormingGate(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	for _, milestone := range []SuperpowerMilestone{
		MilestoneContextExplored,
		MilestoneVisualCompanionDecided,
		MilestoneClarifyingQuestionsComplete,
		MilestoneApproachesProposed,
		MilestoneDesignApproved,
		MilestoneSpecWritten,
		MilestoneSpecCommitted,
		MilestoneSpecSelfReviewed,
		MilestoneUserReviewApproved,
	} {
		state.MarkMilestone(milestone)
	}
	if state.Status != SuperpowerStatusCleared {
		t.Fatalf("status = %q", state.Status)
	}
	if state.Blocked {
		t.Fatalf("gate should not be blocked after approval")
	}
	if !state.MilestoneComplete(MilestoneWritingPlansReady) {
		t.Fatalf("writing plans should be ready")
	}
}

func TestSuperpowerBlocksImplementationIntent(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	result := state.CheckAssistantText("I’ll implement this now by editing internal/runtime/conversation.go.")
	if !result.Blocked {
		t.Fatalf("expected assistant text to be blocked")
	}
	if result.NextRequired == "" || result.Message == "" {
		t.Fatalf("block result should explain next step: %+v", result)
	}
}
```

- [ ] **Step 2: Run tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/runtime -run 'TestSuperpower' -count=1
```

Expected: FAIL with undefined `SuperpowerState`, `NewBundledBrainstormingSuperpowerState`, and milestone constants.

- [ ] **Step 3: Implement the runtime state model**

Create `internal/runtime/superpower_state.go`:

```go
package runtime

import (
	"regexp"
	"strings"
	"time"
)

type SuperpowerSourceType string

type SuperpowerGate string

type SuperpowerStatus string

type SuperpowerMilestone string

const (
	SuperpowerSourceBundled SuperpowerSourceType = "bundled"

	SuperpowerGateBrainstorming SuperpowerGate = "brainstorming_hard_gate"

	SuperpowerStatusInactive           SuperpowerStatus = "inactive"
	SuperpowerStatusActive             SuperpowerStatus = "active"
	SuperpowerStatusAwaitingUserReview SuperpowerStatus = "awaiting_user_review"
	SuperpowerStatusCleared            SuperpowerStatus = "cleared"

	MilestoneContextExplored             SuperpowerMilestone = "context_explored"
	MilestoneVisualCompanionDecided      SuperpowerMilestone = "visual_companion_decided"
	MilestoneClarifyingQuestionsComplete SuperpowerMilestone = "clarifying_questions_complete"
	MilestoneApproachesProposed          SuperpowerMilestone = "approaches_proposed"
	MilestoneDesignApproved              SuperpowerMilestone = "design_approved"
	MilestoneSpecWritten                 SuperpowerMilestone = "spec_written"
	MilestoneSpecCommitted               SuperpowerMilestone = "spec_committed"
	MilestoneSpecSelfReviewed            SuperpowerMilestone = "spec_self_reviewed"
	MilestoneUserReviewApproved          SuperpowerMilestone = "user_review_approved"
	MilestoneWritingPlansReady           SuperpowerMilestone = "writing_plans_ready"
)

var brainstormingMilestones = []SuperpowerMilestone{
	MilestoneContextExplored,
	MilestoneVisualCompanionDecided,
	MilestoneClarifyingQuestionsComplete,
	MilestoneApproachesProposed,
	MilestoneDesignApproved,
	MilestoneSpecWritten,
	MilestoneSpecCommitted,
	MilestoneSpecSelfReviewed,
	MilestoneUserReviewApproved,
	MilestoneWritingPlansReady,
}

type SuperpowerState struct {
	Active        bool                         `json:"active"`
	Skill         string                       `json:"skill,omitempty"`
	SourceType    SuperpowerSourceType         `json:"source_type,omitempty"`
	SourcePath    string                       `json:"source_path,omitempty"`
	Gate          SuperpowerGate               `json:"gate,omitempty"`
	Status        SuperpowerStatus             `json:"status"`
	Blocked       bool                         `json:"blocked"`
	Milestones    map[SuperpowerMilestone]bool `json:"milestones,omitempty"`
	NextRequired  string                       `json:"next_required,omitempty"`
	SpecPath      string                       `json:"spec_path,omitempty"`
	SpecCommit    string                       `json:"spec_commit,omitempty"`
	Message       string                       `json:"message,omitempty"`
	ActivatedAtMS uint64                       `json:"activated_at_ms,omitempty"`
	UpdatedAtMS   uint64                       `json:"updated_at_ms,omitempty"`
	Degraded      bool                         `json:"degraded,omitempty"`
	DegradedReason string                      `json:"degraded_reason,omitempty"`
}

type SuperpowerPublicStatus = SuperpowerState

type SuperpowerBlockResult struct {
	Blocked      bool   `json:"blocked"`
	Reason       string `json:"reason,omitempty"`
	Message      string `json:"message,omitempty"`
	NextRequired string `json:"next_required,omitempty"`
}

func NewBundledBrainstormingSuperpowerState() SuperpowerState {
	now := uint64(time.Now().UnixMilli())
	state := SuperpowerState{
		Active:        true,
		Skill:         "brainstorming",
		SourceType:    SuperpowerSourceBundled,
		SourcePath:    "/Users/dev/autobytaste/taste-code/go/plugins/superpower/assets/skills/brainstorming/SKILL.md",
		Gate:          SuperpowerGateBrainstorming,
		Status:        SuperpowerStatusActive,
		Blocked:       true,
		Milestones:    map[SuperpowerMilestone]bool{},
		NextRequired:  string(MilestoneContextExplored),
		Message:       "Superpower brainstorming gate active; implementation is blocked until the spec is written, committed, self-reviewed, and approved.",
		ActivatedAtMS: now,
		UpdatedAtMS:   now,
	}
	for _, milestone := range brainstormingMilestones {
		state.Milestones[milestone] = false
	}
	return state
}

func (s SuperpowerState) IsActive() bool {
	return s.Active && s.Status != SuperpowerStatusInactive && s.Status != SuperpowerStatusCleared
}

func (s SuperpowerState) PublicStatus() SuperpowerPublicStatus {
	if s.Status == "" {
		s.Status = SuperpowerStatusInactive
	}
	return s
}

func (s *SuperpowerState) MarkMilestone(milestone SuperpowerMilestone) {
	if s == nil || !s.Active {
		return
	}
	if s.Milestones == nil {
		s.Milestones = map[SuperpowerMilestone]bool{}
	}
	s.Milestones[milestone] = true
	s.UpdatedAtMS = uint64(time.Now().UnixMilli())
	s.recomputeBrainstormingGate()
}

func (s SuperpowerState) MilestoneComplete(milestone SuperpowerMilestone) bool {
	return s.Milestones != nil && s.Milestones[milestone]
}

func (s *SuperpowerState) recomputeBrainstormingGate() {
	if s.Gate != SuperpowerGateBrainstorming {
		return
	}
	if s.MilestoneComplete(MilestoneUserReviewApproved) {
		s.Milestones[MilestoneWritingPlansReady] = true
		s.Status = SuperpowerStatusCleared
		s.Blocked = false
		s.NextRequired = string(MilestoneWritingPlansReady)
		s.Message = "Superpower brainstorming gate cleared; writing-plans is allowed."
		return
	}
	if s.MilestoneComplete(MilestoneSpecCommitted) && s.MilestoneComplete(MilestoneSpecSelfReviewed) {
		s.Status = SuperpowerStatusAwaitingUserReview
		s.NextRequired = string(MilestoneUserReviewApproved)
		s.Message = "Waiting for user review approval of the committed Superpower spec."
		return
	}
	s.Status = SuperpowerStatusActive
	s.Blocked = true
	for _, milestone := range brainstormingMilestones {
		if !s.MilestoneComplete(milestone) {
			s.NextRequired = string(milestone)
			return
		}
	}
}

var implementationIntentPattern = regexp.MustCompile(`(?i)(i['’]?ll|i will|let me|now)\s+(implement|edit|modify|create|write code|patch|scaffold|build)|```diff|git apply|cat >|apply_patch`)

func (s SuperpowerState) CheckAssistantText(text string) SuperpowerBlockResult {
	if !s.IsActive() || !s.Blocked || strings.TrimSpace(text) == "" {
		return SuperpowerBlockResult{}
	}
	if implementationIntentPattern.MatchString(text) {
		return SuperpowerBlockResult{
			Blocked:      true,
			Reason:       "superpower_gate_active",
			Message:      "Implementation is blocked by the active brainstorming Superpower gate.",
			NextRequired: s.NextRequired,
		}
	}
	return SuperpowerBlockResult{}
}
```

- [ ] **Step 4: Run tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run 'TestSuperpower' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit runtime state model**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/runtime/superpower_state.go internal/runtime/superpower_state_test.go
git commit -m "feat: add runtime superpower state model"
```

## Task 2: Persist Superpower state with sessions

**Files:**
- Modify: `internal/session/session.go`
- Modify: `internal/session/session_test.go`

- [ ] **Step 1: Write failing session persistence test**

Add to `internal/session/session_test.go`:

```go
func TestSessionPersistsSuperpowerState(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	sess := New()
	sess.Superpower = &SuperpowerState{
		Active:       true,
		Skill:        "brainstorming",
		SourceType:   "bundled",
		SourcePath:   "plugins/superpower/assets/skills/brainstorming/SKILL.md",
		Gate:         "brainstorming_hard_gate",
		Status:       "active",
		Blocked:      true,
		NextRequired: "context_explored",
		Milestones: map[string]bool{
			"context_explored": false,
		},
	}
	if err := sess.SaveToPath(path); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := LoadFromPath(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.Superpower == nil || !loaded.Superpower.Active {
		t.Fatalf("superpower state not loaded: %+v", loaded.Superpower)
	}
	if loaded.Superpower.Skill != "brainstorming" || !loaded.Superpower.Blocked {
		t.Fatalf("unexpected state: %+v", loaded.Superpower)
	}
}
```

- [ ] **Step 2: Run the test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session -run TestSessionPersistsSuperpowerState -count=1
```

Expected: FAIL because `Session.Superpower` and `session.SuperpowerState` do not exist.

- [ ] **Step 3: Add session-local JSON type and field**

In `internal/session/session.go`, add a session-local type near other session metadata types:

```go
type SuperpowerState struct {
	Active         bool            `json:"active"`
	Skill          string          `json:"skill,omitempty"`
	SourceType     string          `json:"source_type,omitempty"`
	SourcePath     string          `json:"source_path,omitempty"`
	Gate           string          `json:"gate,omitempty"`
	Status         string          `json:"status"`
	Blocked        bool            `json:"blocked"`
	Milestones     map[string]bool `json:"milestones,omitempty"`
	NextRequired   string          `json:"next_required,omitempty"`
	SpecPath       string          `json:"spec_path,omitempty"`
	SpecCommit     string          `json:"spec_commit,omitempty"`
	Message        string          `json:"message,omitempty"`
	ActivatedAtMS  uint64          `json:"activated_at_ms,omitempty"`
	UpdatedAtMS    uint64          `json:"updated_at_ms,omitempty"`
	Degraded       bool            `json:"degraded,omitempty"`
	DegradedReason string          `json:"degraded_reason,omitempty"`
}
```

Add this field to `Session`:

```go
Superpower *SuperpowerState `json:"superpower,omitempty"`
```

- [ ] **Step 4: Include Superpower in meta render/parse**

Update the session meta struct used by `renderJSONL`, `parseJSONL`, and `parseLegacyJSON` to include:

```go
Superpower *SuperpowerState `json:"superpower,omitempty"`
```

When rendering metadata, set `Superpower: s.Superpower`. When parsing metadata, assign `sess.Superpower = meta.Superpower`.

- [ ] **Step 5: Run session tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session -run 'TestSessionPersistsSuperpowerState|TestSession' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit session persistence**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/session/session.go internal/session/session_test.go
git commit -m "feat: persist superpower session state"
```

## Task 3: Bridge runtime Superpower state to session state

**Files:**
- Modify: `internal/runtime/superpower_state.go`
- Modify: `internal/runtime/superpower_state_test.go`
- Modify: `internal/runtime/conversation.go`

- [ ] **Step 1: Write failing conversion tests**

Add to `internal/runtime/superpower_state_test.go`:

```go
func TestSuperpowerStateSessionRoundTrip(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	state.MarkMilestone(MilestoneContextExplored)
	persisted := state.ToSessionState()
	loaded := SuperpowerStateFromSession(persisted)
	if loaded.Skill != state.Skill || loaded.Gate != state.Gate {
		t.Fatalf("round trip mismatch: %+v vs %+v", loaded, state)
	}
	if !loaded.MilestoneComplete(MilestoneContextExplored) {
		t.Fatalf("milestone did not round trip")
	}
}
```

- [ ] **Step 2: Run the test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run TestSuperpowerStateSessionRoundTrip -count=1
```

Expected: FAIL because conversion functions do not exist.

- [ ] **Step 3: Implement conversion helpers**

In `internal/runtime/superpower_state.go`, import the session package with alias and add:

```go
import sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"

func (s SuperpowerState) ToSessionState() *sessionpkg.SuperpowerState {
	milestones := map[string]bool{}
	for key, value := range s.Milestones {
		milestones[string(key)] = value
	}
	return &sessionpkg.SuperpowerState{
		Active:         s.Active,
		Skill:          s.Skill,
		SourceType:     string(s.SourceType),
		SourcePath:     s.SourcePath,
		Gate:           string(s.Gate),
		Status:         string(s.Status),
		Blocked:        s.Blocked,
		Milestones:     milestones,
		NextRequired:   s.NextRequired,
		SpecPath:       s.SpecPath,
		SpecCommit:     s.SpecCommit,
		Message:        s.Message,
		ActivatedAtMS:  s.ActivatedAtMS,
		UpdatedAtMS:    s.UpdatedAtMS,
		Degraded:       s.Degraded,
		DegradedReason: s.DegradedReason,
	}
}

func SuperpowerStateFromSession(in *sessionpkg.SuperpowerState) SuperpowerState {
	if in == nil {
		return SuperpowerState{Status: SuperpowerStatusInactive}
	}
	milestones := map[SuperpowerMilestone]bool{}
	for key, value := range in.Milestones {
		milestones[SuperpowerMilestone(key)] = value
	}
	return SuperpowerState{
		Active:         in.Active,
		Skill:          in.Skill,
		SourceType:     SuperpowerSourceType(in.SourceType),
		SourcePath:     in.SourcePath,
		Gate:           SuperpowerGate(in.Gate),
		Status:         SuperpowerStatus(in.Status),
		Blocked:        in.Blocked,
		Milestones:     milestones,
		NextRequired:   in.NextRequired,
		SpecPath:       in.SpecPath,
		SpecCommit:     in.SpecCommit,
		Message:        in.Message,
		ActivatedAtMS:  in.ActivatedAtMS,
		UpdatedAtMS:    in.UpdatedAtMS,
		Degraded:       in.Degraded,
		DegradedReason: in.DegradedReason,
	}
}
```

- [ ] **Step 4: Add runtime accessors that update session state**

In `internal/runtime/conversation.go`, add methods near other runtime getters/setters:

```go
func (r *ConversationRuntime) SuperpowerState() SuperpowerState {
	if r == nil || r.session == nil {
		return SuperpowerState{Status: SuperpowerStatusInactive}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return SuperpowerStateFromSession(r.session.Superpower)
}

func (r *ConversationRuntime) SetSuperpowerState(state SuperpowerState) {
	if r == nil || r.session == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.session.Superpower = state.ToSessionState()
}

func (r *ConversationRuntime) MarkSuperpowerMilestone(milestone SuperpowerMilestone) SuperpowerState {
	if r == nil || r.session == nil {
		return SuperpowerState{Status: SuperpowerStatusInactive}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state := SuperpowerStateFromSession(r.session.Superpower)
	state.MarkMilestone(milestone)
	r.session.Superpower = state.ToSessionState()
	return state
}
```

- [ ] **Step 5: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime ./internal/session -run 'TestSuperpower|TestSessionPersistsSuperpowerState' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit runtime/session bridge**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/runtime/superpower_state.go internal/runtime/superpower_state_test.go internal/runtime/conversation.go
git commit -m "feat: bridge superpower state into runtime sessions"
```

## Task 4: Plugin metadata and `/superpower` command status/activation

**Files:**
- Modify: `plugins/superpower/tools/superpower.py`
- Modify: `internal/commands/slash_commands.go`
- Modify: `internal/commands/slash_commands_test.go`

- [ ] **Step 1: Write failing command tests**

Add tests to `internal/commands/slash_commands_test.go` using existing command registry test helpers. The tests should assert:

```go
func TestSuperpowerPayloadStatus(t *testing.T) {
	payload, err := superpowerPayloadFromText("status")
	if err != nil {
		t.Fatalf("payload: %v", err)
	}
	if !strings.Contains(payload, `"action":"status"`) {
		t.Fatalf("payload = %s", payload)
	}
}

func TestSuperpowerRunBrainstormingActivatesRuntimeGate(t *testing.T) {
	sess := session.New()
	rt := runtime.NewConversationRuntime(sess, nil, runtime.NewToolExecutor(t.TempDir()))
	ctx := &CommandContext{
		CWD: t.TempDir(),
		ActiveRuntime: func() *runtime.ConversationRuntime { return rt },
	}
	reg := NewCommandRegistry(ctx)
	_, err := reg.handleSuperpower("run brainstorming", ctx)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	state := rt.SuperpowerState()
	if state.Skill != "brainstorming" || !state.Blocked {
		t.Fatalf("state not active: %+v", state)
	}
}
```

If the existing constructor signature differs, adapt the test to the current `NewConversationRuntime` signature and keep the assertions identical.

- [ ] **Step 2: Run command tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/commands -run 'TestSuperpowerPayloadStatus|TestSuperpowerRunBrainstormingActivatesRuntimeGate' -count=1
```

Expected: FAIL because `status` is not parsed and activation is not wired.

- [ ] **Step 3: Add plugin metadata**

In `plugins/superpower/tools/superpower.py`, add helpers:

```python
GATED_SKILLS = {
    "brainstorming": "brainstorming_hard_gate",
}


def enrich_skill(summary: dict) -> dict:
    name = summary.get("name", "")
    gate = GATED_SKILLS.get(name)
    return {
        **summary,
        "source_type": "bundled",
        "runtime_gated": bool(gate),
        "gate": gate or "",
    }
```

Update `read_skill`, `iter_skills`, `search_skills`, and `run_prompt` to return `enrich_skill(...)` results. Add:

```python
elif action == "status":
    ok({"status": {"source_type": "bundled", "skills_dir": str(SKILLS), "gated_skills": GATED_SKILLS}})
```

- [ ] **Step 4: Parse `status` and activate runtime state in slash command**

In `superpowerPayloadFromText`, add:

```go
case "status":
	payload := map[string]interface{}{"action": "status"}
	applyGSDArgs(payload, fields[1:], "")
	return marshalPluginPayload(payload)
```

In `handleSuperpower`, after successful plugin execution, detect `run brainstorming` from parsed fields or payload and activate runtime state:

```go
if superpowerRunActivatesBrainstorming(args) && ctx != nil && ctx.ActiveRuntime != nil {
	rt := ctx.ActiveRuntime()
	if rt != nil {
		state := runtime.NewBundledBrainstormingSuperpowerState()
		rt.SetSuperpowerState(state)
	}
}
```

Add helper:

```go
func superpowerRunActivatesBrainstorming(args string) bool {
	fields, err := shellFields(strings.TrimSpace(args))
	if err != nil || len(fields) < 2 {
		return false
	}
	action := strings.ToLower(fields[0])
	return (action == "run" || action == "use" || action == "skill") && strings.EqualFold(fields[1], "brainstorming")
}
```

- [ ] **Step 5: Run command and plugin smoke tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/commands -run 'TestSuperpower' -count=1
python3 plugins/superpower/tools/superpower.py <<<'{"action":"list","max_results":3}'
python3 plugins/superpower/tools/superpower.py <<<'{"action":"status"}'
```

Expected: Go tests PASS. Python JSON includes `source_type`, `runtime_gated`, and `gated_skills`.

- [ ] **Step 6: Commit plugin and command activation**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add plugins/superpower/tools/superpower.py internal/commands/slash_commands.go internal/commands/slash_commands_test.go
git commit -m "feat: activate bundled superpower gates from slash command"
```

## Task 5: Gate blocking for tools, slash commands, and assistant text

**Files:**
- Modify: `internal/runtime/tool_executor.go`
- Modify: `internal/runtime/conversation.go`
- Modify: `internal/runtime/tool_executor_test.go`
- Modify: `internal/runtime/conversation_test.go`
- Modify: `internal/commands/slash_commands.go`
- Modify: `internal/commands/slash_commands_test.go`

- [ ] **Step 1: Write failing runtime blocking tests**

Add to `internal/runtime/tool_executor_test.go`:

```go
func TestSuperpowerGateBlocksImplementationTool(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	result := state.CheckToolAllowed("write_file", `{"path":"internal/runtime/foo.go","content":"package runtime"}`)
	if !result.Blocked {
		t.Fatalf("write_file should be blocked")
	}
}

func TestSuperpowerGateAllowsSpecWrite(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	result := state.CheckToolAllowed("write_file", `{"path":"docs/superpowers/specs/2026-05-08-demo-design.md","content":"# Demo"}`)
	if result.Blocked {
		t.Fatalf("spec write should be allowed: %+v", result)
	}
}
```

Add to `internal/runtime/conversation_test.go`:

```go
func TestSuperpowerAssistantPreflightBlocksImplementation(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	blocked := state.CheckAssistantText("I will implement this by editing the runtime now.")
	if !blocked.Blocked {
		t.Fatalf("assistant implementation text should be blocked")
	}
}
```

- [ ] **Step 2: Run tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run 'TestSuperpowerGate|TestSuperpowerAssistant' -count=1
```

Expected: FAIL because `CheckToolAllowed` does not exist.

- [ ] **Step 3: Add tool policy to `superpower_state.go`**

Add:

```go
func (s SuperpowerState) CheckToolAllowed(toolName, input string) SuperpowerBlockResult {
	if !s.IsActive() || !s.Blocked {
		return SuperpowerBlockResult{}
	}
	name := strings.ToLower(strings.TrimSpace(toolName))
	if isAllowedBrainstormingTool(name, input) {
		return SuperpowerBlockResult{}
	}
	if isImplementationTool(name) {
		return SuperpowerBlockResult{
			Blocked:      true,
			Reason:       "superpower_gate_active",
			Message:      "Tool execution is blocked by the active brainstorming Superpower gate.",
			NextRequired: s.NextRequired,
		}
	}
	return SuperpowerBlockResult{}
}

func isImplementationTool(name string) bool {
	switch name {
	case "write_file", "edit_file", "notebook_edit", "bash", "agent", "team_create", "autonomous", "automation", "task_create", "run_task_packet", "worker_create":
		return true
	default:
		return false
	}
}

func isAllowedBrainstormingTool(name, input string) bool {
	if name == "todo_write" || name == "read_file" || name == "grep_search" || name == "glob_search" || name == "web_fetch" || name == "web_search" {
		return true
	}
	if name == "write_file" || name == "edit_file" {
		return strings.Contains(input, "docs/superpowers/specs/") && strings.Contains(input, "-design.md")
	}
	if name == "bash" {
		lower := strings.ToLower(input)
		return strings.Contains(lower, "git commit") && strings.Contains(lower, "docs/superpowers/specs/")
	}
	return false
}
```

- [ ] **Step 4: Wire checks into runtime tool execution path**

Add a gate-aware wrapper in `ConversationRuntime` before model tool calls are executed. If direct wrapping is easiest, introduce a small `superpowerGateToolExecutor` in `conversation.go` when constructing or using `r.toolExecutor`:

```go
type superpowerGateToolExecutor struct {
	base  ToolExecutor
	state func() SuperpowerState
}

func (e superpowerGateToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	if result := e.state().CheckToolAllowed(toolName, input); result.Blocked {
		data, _ := json.Marshal(result)
		return string(data), fmt.Errorf(result.Message)
	}
	return e.base.Execute(ctx, toolName, input)
}
```

Use this wrapper only for conversation runtime tool execution so standalone `NewToolExecutor` callers still work unless explicitly gated.

- [ ] **Step 5: Add slash command blocking helper**

In `internal/commands/slash_commands.go`, add early command blocking in `Execute` or equivalent command dispatch:

```go
func commandBlockedBySuperpowerGate(commandName string, ctx *CommandContext) (string, bool) {
	if ctx == nil || ctx.ActiveRuntime == nil {
		return "", false
	}
	state := ctx.ActiveRuntime().SuperpowerState()
	result := state.CheckToolAllowed(commandNameToGateTool(commandName), "")
	if !result.Blocked {
		return "", false
	}
	return fmt.Sprintf("Superpower gate blocked /%s: %s Next required: %s", commandName, result.Message, result.NextRequired), true
}

func commandNameToGateTool(name string) string {
	switch strings.ToLower(name) {
	case "agent", "agents":
		return "agent"
	case "team":
		return "team_create"
	case "autonomous", "auto":
		return "autonomous"
	case "automation", "automate":
		return "automation"
	default:
		return name
	}
}
```

Call it after parsing command name and before invoking handlers.

- [ ] **Step 6: Run runtime and command blocking tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime ./internal/commands -run 'TestSuperpower|TestCommand' -count=1
```

Expected: PASS for Superpower-related tests.

- [ ] **Step 7: Commit gate blocking**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/runtime/superpower_state.go internal/runtime/tool_executor.go internal/runtime/conversation.go internal/runtime/tool_executor_test.go internal/runtime/conversation_test.go internal/commands/slash_commands.go internal/commands/slash_commands_test.go
git commit -m "feat: block implementation during superpower gates"
```

## Task 6: Milestone inference for spec writes, commits, and user approval

**Files:**
- Modify: `internal/runtime/superpower_state.go`
- Modify: `internal/runtime/superpower_state_test.go`
- Modify: `internal/runtime/conversation.go`
- Modify: `internal/runtime/tool_executor.go`

- [ ] **Step 1: Write failing inference tests**

Add to `internal/runtime/superpower_state_test.go`:

```go
func TestSuperpowerInfersSpecWrite(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	state.InferFromToolResult("write_file", `{"path":"docs/superpowers/specs/2026-05-08-demo-design.md"}`, "")
	if !state.MilestoneComplete(MilestoneSpecWritten) {
		t.Fatalf("spec write not inferred")
	}
	if state.SpecPath != "docs/superpowers/specs/2026-05-08-demo-design.md" {
		t.Fatalf("spec path = %q", state.SpecPath)
	}
}

func TestSuperpowerInfersUserApprovalAfterSpecCommit(t *testing.T) {
	state := NewBundledBrainstormingSuperpowerState()
	state.MarkMilestone(MilestoneSpecWritten)
	state.MarkMilestone(MilestoneSpecCommitted)
	state.MarkMilestone(MilestoneSpecSelfReviewed)
	if !state.InferFromUserText("approved, proceed") {
		t.Fatalf("approval should be inferred")
	}
	if state.Status != SuperpowerStatusCleared {
		t.Fatalf("status = %q", state.Status)
	}
}
```

- [ ] **Step 2: Run tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run 'TestSuperpowerInfers' -count=1
```

Expected: FAIL because inference methods do not exist.

- [ ] **Step 3: Implement inference methods**

Add to `internal/runtime/superpower_state.go`:

```go
func (s *SuperpowerState) InferFromToolResult(toolName, input, output string) bool {
	if s == nil || s.Gate != SuperpowerGateBrainstorming {
		return false
	}
	combined := input + "\n" + output
	path := extractSuperpowerSpecPath(combined)
	if path == "" {
		return false
	}
	s.SpecPath = path
	s.MarkMilestone(MilestoneSpecWritten)
	if strings.EqualFold(toolName, "bash") && strings.Contains(strings.ToLower(combined), "git commit") {
		s.MarkMilestone(MilestoneSpecCommitted)
	}
	return true
}

func (s *SuperpowerState) InferFromUserText(text string) bool {
	if s == nil || s.Gate != SuperpowerGateBrainstorming {
		return false
	}
	if !s.MilestoneComplete(MilestoneSpecWritten) || !s.MilestoneComplete(MilestoneSpecCommitted) || !s.MilestoneComplete(MilestoneSpecSelfReviewed) {
		return false
	}
	lower := strings.ToLower(text)
	for _, phrase := range []string{"approved", "looks good", "proceed", "start the plan", "start implementation"} {
		if strings.Contains(lower, phrase) {
			s.MarkMilestone(MilestoneUserReviewApproved)
			return true
		}
	}
	return false
}

func extractSuperpowerSpecPath(text string) string {
	re := regexp.MustCompile(`docs/superpowers/specs/[0-9]{4}-[0-9]{2}-[0-9]{2}-[^\s"']+-design\.md`)
	return re.FindString(text)
}
```

- [ ] **Step 4: Wire inference after tool calls and user input**

In the runtime tool execution wrapper, after successful allowed execution, call `InferFromToolResult` on a copy of the state and persist it with `SetSuperpowerState`.

In `RunTurn` or the earliest user-turn entry point, call `InferFromUserText(input)` and persist state before model request. Keep this conservative: inference should only clear gates after spec write, commit, and self-review milestones exist.

- [ ] **Step 5: Run inference tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/runtime -run 'TestSuperpower' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit milestone inference**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/runtime/superpower_state.go internal/runtime/superpower_state_test.go /Users/dev/autobytaste/taste-code/go/internal/runtime/conversation.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_executor.go
git commit -m "feat: infer superpower gate milestones"
```

## Task 7: Web API status and streaming events

**Files:**
- Modify: `internal/webui/server.go`
- Modify: `internal/webui/server_test.go`
- Modify: `internal/types/stream_event.go` or existing event file if stream event kinds live elsewhere

- [x] **Step 1: Write failing Web API test**

Add to `internal/webui/server_test.go`:

```go
func TestSessionIncludesSuperpowerStatus(t *testing.T) {
	cfg := Config{
		Submit: func(ctx context.Context, input string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			return tui.BubbleREPLSubmitResult{}, nil
		},
		SessionID: "session-1",
		CWD:       t.TempDir(),
	}
	// Add or use existing test hook to provide runtime/session status.
	handler := NewHandler(cfg)
	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `"superpower"`) {
		t.Fatalf("response missing superpower: %s", rr.Body.String())
	}
}
```

Adapt to the existing `server_test.go` helpers if they already build a configured runtime-backed handler.

- [x] **Step 2: Run Web test and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/webui -run TestSessionIncludesSuperpowerStatus -count=1
```

Expected: FAIL because `/api/session` lacks `superpower`.

- [x] **Step 3: Add Superpower status provider to Web config**

In `internal/webui/server.go`, add to `Config`:

```go
SuperpowerStatus func() runtimepkg.SuperpowerPublicStatus
```

In the session/status response struct, add:

```go
Superpower runtimepkg.SuperpowerPublicStatus `json:"superpower"`
```

Populate with:

```go
if s.cfg.SuperpowerStatus != nil {
	response.Superpower = s.cfg.SuperpowerStatus()
} else {
	response.Superpower = runtimepkg.SuperpowerState{}.PublicStatus()
}
```

- [x] **Step 4: Wire config from CLI runtime setup**

In `cmd/tastecode/main.go`, where `webui.Config` is constructed, set:

```go
SuperpowerStatus: func() runtimepkg.SuperpowerPublicStatus {
	if activeRuntime == nil {
		return runtimepkg.SuperpowerState{}.PublicStatus()
	}
	return activeRuntime.SuperpowerState().PublicStatus()
},
```

Use the actual active runtime variable names in that function.

- [x] **Step 5: Add stream event kind**

If stream events use typed constants, add `superpower_state_changed` and include the public status payload when gates activate, milestones change, block, or clear. If the stream already supports generic status events, use that existing event envelope with `kind: "superpower_state_changed"`.

- [x] **Step 6: Run Web tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/webui /Users/dev/autobytaste/taste-code/go/cmd/tastecode -run 'TestSessionIncludesSuperpowerStatus|TestWeb' -count=1
```

Expected: PASS for targeted tests.

- [x] **Step 7: Commit Web API integration**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add /Users/dev/autobytaste/taste-code/go/internal/webui/server.go /Users/dev/autobytaste/taste-code/go/internal/webui/server_test.go /Users/dev/autobytaste/taste-code/go/cmd/tastecode/main.go /Users/dev/autobytaste/taste-code/go/internal/types/stream_event.go
git commit -m "feat: expose superpower status in web api"
```

## Task 8: TUI status and `/status` rendering

**Files:**
- Modify: `internal/commands/slash_commands.go`
- Modify: `internal/commands/slash_commands_test.go`
- Modify: `internal/tui/status_bar.go`
- Modify: `internal/tui/status_bar_test.go`
- Modify: `internal/tui/bubble_repl.go`

- [x] **Step 1: Write failing `/status` and `/superpower status` tests**

Add to `internal/commands/slash_commands_test.go`:

```go
func TestSuperpowerStatusRendersActiveGate(t *testing.T) {
	sess := session.New()
	rt := runtime.NewConversationRuntime(sess, nil, runtime.NewToolExecutor(t.TempDir()))
	rt.SetSuperpowerState(runtime.NewBundledBrainstormingSuperpowerState())
	ctx := &CommandContext{ActiveRuntime: func() *runtime.ConversationRuntime { return rt }}
	reg := NewCommandRegistry(ctx)
	out, err := reg.handleSuperpower("status", ctx)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if !strings.Contains(out, "brainstorming") || !strings.Contains(out, "gate active") {
		t.Fatalf("unexpected output: %s", out)
	}
}
```

- [x] **Step 2: Run tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/commands -run TestSuperpowerStatusRendersActiveGate -count=1
```

Expected: FAIL because status rendering is not implemented.

- [x] **Step 3: Implement `/superpower status` rendering**

In `handleSuperpower`, special-case `status` before plugin invocation:

```go
if strings.EqualFold(strings.TrimSpace(args), "status") {
	if ctx == nil || ctx.ActiveRuntime == nil || ctx.ActiveRuntime() == nil {
		return "Superpower: inactive", nil
	}
	return renderSuperpowerStatus(ctx.ActiveRuntime().SuperpowerState().PublicStatus()), nil
}
```

Add:

```go
func renderSuperpowerStatus(status runtime.SuperpowerPublicStatus) string {
	if !status.Active || status.Status == runtime.SuperpowerStatusInactive {
		return "Superpower: inactive"
	}
	state := "gate active"
	if status.Status == runtime.SuperpowerStatusAwaitingUserReview {
		state = "awaiting user review"
	}
	if status.Status == runtime.SuperpowerStatusCleared {
		state = "cleared"
	}
	return fmt.Sprintf("Superpower: %s · %s\n  Gate: %s\n  Blocked: %t\n  Next required: %s\n  Spec: %s", status.Skill, state, status.Gate, status.Blocked, status.NextRequired, status.SpecPath)
}
```

- [x] **Step 4: Add TUI badge rendering**

In `internal/tui/status_bar.go`, add a field to the status model if one exists:

```go
Superpower string
```

When rendering, append a compact segment if non-empty:

```go
if strings.TrimSpace(model.Superpower) != "" {
	segments = append(segments, "Superpower: "+model.Superpower)
}
```

In `bubble_repl.go`, populate it from the active runtime status provider or command context.

- [x] **Step 5: Run command and TUI tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/commands /Users/dev/autobytaste/taste-code/go/internal/tui -run 'TestSuperpower|TestStatus' -count=1
```

Expected: PASS.

- [x] **Step 6: Commit TUI status**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add /Users/dev/autobytaste/taste-code/go/internal/commands/slash_commands.go /Users/dev/autobytaste/taste-code/go/internal/commands/slash_commands_test.go /Users/dev/autobytaste/taste-code/go/internal/tui/status_bar.go /Users/dev/autobytaste/taste-code/go/internal/tui/status_bar_test.go /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl.go
git commit -m "feat: show superpower gate status in tui"
```

## Task 9: Flutter runtime model and UI indicator

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Write failing Dart model tests**

Add to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('RuntimeSuperpowerStatus parses active gate status', () {
  final status = RuntimeSuperpowerStatus.fromJson({
    'active': true,
    'skill': 'brainstorming',
    'gate': 'brainstorming_hard_gate',
    'status': 'active',
    'next_required': 'context_explored',
    'blocked': true,
    'spec_path': '',
  });

  expect(status.active, isTrue);
  expect(status.skill, 'brainstorming');
  expect(status.blocked, isTrue);
  expect(status.label, 'brainstorming · gate active');
});

test('RuntimeSuperpowerStatus handles missing object as inactive', () {
  final status = RuntimeSuperpowerStatus.fromJson(null);
  expect(status.active, isFalse);
  expect(status.label, 'Superpower inactive');
});
```

- [x] **Step 2: Run Flutter test and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name RuntimeSuperpowerStatus
```

Expected: FAIL because `RuntimeSuperpowerStatus` does not exist.

- [x] **Step 3: Implement Dart runtime model**

In `runtime_models.dart`, add:

```dart
class RuntimeSuperpowerStatus {
  const RuntimeSuperpowerStatus({
    required this.active,
    required this.skill,
    required this.gate,
    required this.status,
    required this.nextRequired,
    required this.blocked,
    required this.specPath,
    required this.message,
  });

  factory RuntimeSuperpowerStatus.fromJson(Object? json) {
    if (json is! Map) {
      return const RuntimeSuperpowerStatus.inactive();
    }
    return RuntimeSuperpowerStatus(
      active: json['active'] == true,
      skill: (json['skill'] ?? '').toString(),
      gate: (json['gate'] ?? '').toString(),
      status: (json['status'] ?? 'inactive').toString(),
      nextRequired: (json['next_required'] ?? '').toString(),
      blocked: json['blocked'] == true,
      specPath: (json['spec_path'] ?? '').toString(),
      message: (json['message'] ?? '').toString(),
    );
  }

  const RuntimeSuperpowerStatus.inactive()
      : active = false,
        skill = '',
        gate = '',
        status = 'inactive',
        nextRequired = '',
        blocked = false,
        specPath = '',
        message = '';

  final bool active;
  final String skill;
  final String gate;
  final String status;
  final String nextRequired;
  final bool blocked;
  final String specPath;
  final String message;

  String get label {
    if (!active) {
      return 'Superpower inactive';
    }
    if (status == 'awaiting_user_review') {
      return '$skill · awaiting review';
    }
    if (status == 'cleared') {
      return '$skill · cleared';
    }
    return '$skill · gate active';
  }
}
```

Add `RuntimeSuperpowerStatus superpower` to the existing runtime context/session model that parses `/api/session`, defaulting to inactive.

- [x] **Step 4: Render the UI indicator**

In the conversation/runtime chrome, add a small badge when `status.superpower.active` is true:

```dart
Widget superpowerBadge(RuntimeSuperpowerStatus status) {
  if (!status.active) {
    return const SizedBox.shrink();
  }
  return Tooltip(
    message: status.message.isEmpty ? 'Next: ${status.nextRequired}' : status.message,
    child: Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
      decoration: BoxDecoration(
        color: status.blocked ? const Color(0xFF3B2F11) : const Color(0xFF143323),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text('Superpower: ${status.label}'),
    ),
  );
}
```

Use existing app theme colors if equivalent helpers are already present.

- [x] **Step 5: Run Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name RuntimeSuperpowerStatus
```

Expected: PASS.

- [x] **Step 6: Commit Flutter model and badge**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/main.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: show superpower gate status in flutter"
```

## Task 10: End-to-end verification and docs touch-up

**Files:**
- Modify: `go/README.md`
- Modify: `docs/superpowers/specs/2026-05-08-runtime-superpower-gates-design.md` only if implementation clarifies a name without changing scope

- [ ] **Step 1: Add README usage snippet**

In `go/README.md`, add a short subsection near slash commands or plugin/skill loading:

```markdown
### Superpower workflow gates

Bundled Superpowers can be loaded with `/superpower`. The first runtime-gated workflow is brainstorming:

```sh
/superpower run brainstorming
/superpower status
```

While the brainstorming gate is active, implementation actions are blocked until the design spec is written, committed, self-reviewed, and approved for the `writing-plans` handoff.
```
```

- [ ] **Step 2: Run Go targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/runtime /Users/dev/autobytaste/taste-code/go/internal/session /Users/dev/autobytaste/taste-code/go/internal/commands /Users/dev/autobytaste/taste-code/go/internal/webui /Users/dev/autobytaste/taste-code/go/internal/tui /Users/dev/autobytaste/taste-code/go/cmd/tastecode -run 'Superpower|SessionIncludesSuperpower|Status' -count=1
```

Expected: PASS.

- [ ] **Step 3: Run broader Go tests for touched packages**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/runtime /Users/dev/autobytaste/taste-code/go/internal/session /Users/dev/autobytaste/taste-code/go/internal/commands /Users/dev/autobytaste/taste-code/go/internal/webui /Users/dev/autobytaste/taste-code/go/internal/tui /Users/dev/autobytaste/taste-code/go/cmd/tastecode
```

Expected: PASS.

- [ ] **Step 4: Run Flutter targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 5: Manual smoke test in TUI**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go run /Users/dev/autobytaste/taste-code/go/cmd/tastecode
```

Then manually enter:

```text
/superpower run brainstorming
/superpower status
/status
```

Expected: status shows `Superpower: brainstorming · gate active`, blocked is true, and next required milestone is visible.

- [ ] **Step 6: Manual Web API smoke test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go run /Users/dev/autobytaste/taste-code/go/cmd/tastecode web
curl -s http://127.0.0.1:8765/api/session | jq '.superpower'
```

Expected: JSON contains an object with `active`, `status`, `blocked`, and `next_required` fields. If no gate is active, `status` is `inactive`.

- [ ] **Step 7: Final commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/README.md /Users/dev/autobytaste/taste-code/go/docs/superpowers/specs/2026-05-08-runtime-superpower-gates-design.md
git commit -m "docs: document superpower workflow gates"
```

## Self-review

**Spec coverage:** This plan covers bundled discovery/loading metadata, runtime-owned state, brainstorming gate activation, deterministic blocking, assistant preflight, milestone inference, session persistence, TUI status, Web API status/events, Flutter parsing/rendering, error handling, and tests.

**Completeness scan:** The plan avoids vague instructions. Each task names exact files, commands, expected results, and concrete code shapes.

**Type consistency:** Go state names are consistently `SuperpowerState`, `SuperpowerPublicStatus`, `SuperpowerMilestone`, and `SuperpowerStatus`. JSON field names match the spec: `source_type`, `source_path`, `next_required`, `spec_path`, and `spec_commit`. Dart field names map directly to those JSON names.
