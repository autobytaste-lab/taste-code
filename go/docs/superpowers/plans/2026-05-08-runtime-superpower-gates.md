# Runtime AutoByTaste Gates Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add runtime-owned bundled AutoByTaste workflow state, initially enforcing the `brainstorming` hard gate and exposing status to TUI, Web API, and Flutter.

**Architecture:** Add a focused `internal/runtime/AutoByTaste_state.go` policy/model unit, persist its state on `session.Session`, activate it from `/AutoByTaste run brainstorming`, and wrap tool/slash/assistant-flow preflight checks around the existing runtime and command paths. The bundled Python plugin remains responsible for loading skill content, but it returns richer metadata so Go can recognize gated skills.

**Tech Stack:** Go runtime and command tests, JSONL session persistence, plugin Python tool, Web API handlers, Flutter/Dart runtime models and widget tests.

---

## File structure

- Create `internal/runtime/AutoByTaste_state.go`: runtime model, milestone policy, gate activation, status rendering, block decisions, assistant-intent detection, and JSON-friendly structs.
- Create `internal/runtime/AutoByTaste_state_test.go`: unit tests for activation, milestones, policy clearing, block decisions, and assistant preflight.
- Modify `internal/session/session.go`: persist `AutoByTaste *runtime-compatible state` through JSONL session metadata without creating an import cycle.
- Modify `internal/session/session_test.go`: JSONL save/load coverage for AutoByTaste state.
- Modify `plugins/AutoByTaste/tools/AutoByTaste.py`: emit source/gate metadata for bundled skills and add `status` action support payload shape.
- Modify `internal/commands/slash_commands.go`: add `/AutoByTaste status`, activate runtime state on `run brainstorming`, normalize plugin errors, block slash implementation commands when gated.
- Modify `internal/commands/slash_commands_test.go`: command parsing, activation, status, conflict, and blocking tests.
- Modify `internal/runtime/tool_executor.go` and `internal/runtime/conversation.go`: runtime gate checks for tool calls and assistant text preflight.
- Modify `internal/runtime/conversation_test.go` and `internal/runtime/tool_executor_test.go`: blocked tool and assistant response tests.
- Modify `internal/webui/server.go` and `internal/webui/server_test.go`: include `AutoByTaste` status in session/status JSON and stream gate events.
- Modify `internal/tui/bubble_repl.go`, `internal/tui/status_bar.go`, and matching tests: display concise AutoByTaste badge/status.
- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`: parse `AutoByTaste` status into a Dart model.
- Modify Flutter UI components that render runtime chrome/status, likely `clients/flutter/tastecode_ui/lib/main.dart` and/or `lib/src/components/conversation.dart`: show the active gate indicator and blocked messages.
- Modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart`: model parsing and state labels.

## Task 1: Runtime AutoByTaste state model and policy

**Files:**
- Create: `internal/runtime/AutoByTaste_state.go`
- Create: `internal/runtime/AutoByTaste_state_test.go`

- [x] **Step 1: Write failing tests for default, activation, milestones, and status**

Add `internal/runtime/AutoByTaste_state_test.go`:

```go
package runtime

import "testing"

func TestAutoByTastetateDefaultStatus(t *testing.T) {
	state := AutoByTastetate{}
	if state.IsActive() {
		t.Fatalf("zero state should not be active")
	}
	status := state.PublicStatus()
	if status.Active || status.Blocked || status.Status != AutoByTastetatusInactive {
		t.Fatalf("unexpected zero status: %+v", status)
	}
}

func TestActivateBundledBrainstormingGate(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	if !state.IsActive() {
		t.Fatalf("brainstorming gate should be active")
	}
	if state.Skill != "brainstorming" {
		t.Fatalf("skill = %q", state.Skill)
	}
	if state.SourceType != AutoByTasteourceBundled {
		t.Fatalf("source type = %q", state.SourceType)
	}
	if state.Gate != AutoByTasteGateBrainstorming {
		t.Fatalf("gate = %q", state.Gate)
	}
	if !state.Blocked {
		t.Fatalf("brainstorming should block implementation")
	}
	if state.NextRequired == "" {
		t.Fatalf("next required should be populated")
	}
}

func TestAutoByTasteMilestonesClearBrainstormingGate(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	for _, milestone := range []AutoByTasteMilestone{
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
	if state.Status != AutoByTastetatusCleared {
		t.Fatalf("status = %q", state.Status)
	}
	if state.Blocked {
		t.Fatalf("gate should not be blocked after approval")
	}
	if !state.MilestoneComplete(MilestoneWritingPlansReady) {
		t.Fatalf("writing plans should be ready")
	}
}

func TestAutoByTasteBlocksImplementationIntent(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	result := state.CheckAssistantText("I’ll implement this now by editing internal/runtime/conversation.go.")
	if !result.Blocked {
		t.Fatalf("expected assistant text to be blocked")
	}
	if result.NextRequired == "" || result.Message == "" {
		t.Fatalf("block result should explain next step: %+v", result)
	}
}
```

- [x] **Step 2: Run tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/runtime -run 'TestAutoByTaste' -count=1
```

Expected: FAIL with undefined `AutoByTastetate`, `NewBundledBrainstormingAutoByTastetate`, and milestone constants.

- [x] **Step 3: Implement the runtime state model**

Create `internal/runtime/AutoByTaste_state.go`:

```go
package runtime

import (
	"regexp"
	"strings"
	"time"
)

type AutoByTasteourceType string

type AutoByTasteGate string

type AutoByTastetatus string

type AutoByTasteMilestone string

const (
	AutoByTasteourceBundled AutoByTasteourceType = "bundled"

	AutoByTasteGateBrainstorming AutoByTasteGate = "brainstorming_hard_gate"

	AutoByTastetatusInactive           AutoByTastetatus = "inactive"
	AutoByTastetatusActive             AutoByTastetatus = "active"
	AutoByTastetatusAwaitingUserReview AutoByTastetatus = "awaiting_user_review"
	AutoByTastetatusCleared            AutoByTastetatus = "cleared"

	MilestoneContextExplored             AutoByTasteMilestone = "context_explored"
	MilestoneVisualCompanionDecided      AutoByTasteMilestone = "visual_companion_decided"
	MilestoneClarifyingQuestionsComplete AutoByTasteMilestone = "clarifying_questions_complete"
	MilestoneApproachesProposed          AutoByTasteMilestone = "approaches_proposed"
	MilestoneDesignApproved              AutoByTasteMilestone = "design_approved"
	MilestoneSpecWritten                 AutoByTasteMilestone = "spec_written"
	MilestoneSpecCommitted               AutoByTasteMilestone = "spec_committed"
	MilestoneSpecSelfReviewed            AutoByTasteMilestone = "spec_self_reviewed"
	MilestoneUserReviewApproved          AutoByTasteMilestone = "user_review_approved"
	MilestoneWritingPlansReady           AutoByTasteMilestone = "writing_plans_ready"
)

var brainstormingMilestones = []AutoByTasteMilestone{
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

type AutoByTastetate struct {
	Active        bool                         `json:"active"`
	Skill         string                       `json:"skill,omitempty"`
	SourceType    AutoByTasteourceType         `json:"source_type,omitempty"`
	SourcePath    string                       `json:"source_path,omitempty"`
	Gate          AutoByTasteGate               `json:"gate,omitempty"`
	Status        AutoByTastetatus             `json:"status"`
	Blocked       bool                         `json:"blocked"`
	Milestones    map[AutoByTasteMilestone]bool `json:"milestones,omitempty"`
	NextRequired  string                       `json:"next_required,omitempty"`
	SpecPath      string                       `json:"spec_path,omitempty"`
	SpecCommit    string                       `json:"spec_commit,omitempty"`
	Message       string                       `json:"message,omitempty"`
	ActivatedAtMS uint64                       `json:"activated_at_ms,omitempty"`
	UpdatedAtMS   uint64                       `json:"updated_at_ms,omitempty"`
	Degraded      bool                         `json:"degraded,omitempty"`
	DegradedReason string                      `json:"degraded_reason,omitempty"`
}

type AutoByTastePublicStatus = AutoByTastetate

type AutoByTasteBlockResult struct {
	Blocked      bool   `json:"blocked"`
	Reason       string `json:"reason,omitempty"`
	Message      string `json:"message,omitempty"`
	NextRequired string `json:"next_required,omitempty"`
}

func NewBundledBrainstormingAutoByTastetate() AutoByTastetate {
	now := uint64(time.Now().UnixMilli())
	state := AutoByTastetate{
		Active:        true,
		Skill:         "brainstorming",
		SourceType:    AutoByTasteourceBundled,
		SourcePath:    "/Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/brainstorming/SKILL.md",
		Gate:          AutoByTasteGateBrainstorming,
		Status:        AutoByTastetatusActive,
		Blocked:       true,
		Milestones:    map[AutoByTasteMilestone]bool{},
		NextRequired:  string(MilestoneContextExplored),
		Message:       "AutoByTaste brainstorming gate active; implementation is blocked until the spec is written, committed, self-reviewed, and approved.",
		ActivatedAtMS: now,
		UpdatedAtMS:   now,
	}
	for _, milestone := range brainstormingMilestones {
		state.Milestones[milestone] = false
	}
	return state
}

func (s AutoByTastetate) IsActive() bool {
	return s.Active && s.Status != AutoByTastetatusInactive && s.Status != AutoByTastetatusCleared
}

func (s AutoByTastetate) PublicStatus() AutoByTastePublicStatus {
	if s.Status == "" {
		s.Status = AutoByTastetatusInactive
	}
	return s
}

func (s *AutoByTastetate) MarkMilestone(milestone AutoByTasteMilestone) {
	if s == nil || !s.Active {
		return
	}
	if s.Milestones == nil {
		s.Milestones = map[AutoByTasteMilestone]bool{}
	}
	s.Milestones[milestone] = true
	s.UpdatedAtMS = uint64(time.Now().UnixMilli())
	s.recomputeBrainstormingGate()
}

func (s AutoByTastetate) MilestoneComplete(milestone AutoByTasteMilestone) bool {
	return s.Milestones != nil && s.Milestones[milestone]
}

func (s *AutoByTastetate) recomputeBrainstormingGate() {
	if s.Gate != AutoByTasteGateBrainstorming {
		return
	}
	if s.MilestoneComplete(MilestoneUserReviewApproved) {
		s.Milestones[MilestoneWritingPlansReady] = true
		s.Status = AutoByTastetatusCleared
		s.Blocked = false
		s.NextRequired = string(MilestoneWritingPlansReady)
		s.Message = "AutoByTaste brainstorming gate cleared; writing-plans is allowed."
		return
	}
	if s.MilestoneComplete(MilestoneSpecCommitted) && s.MilestoneComplete(MilestoneSpecSelfReviewed) {
		s.Status = AutoByTastetatusAwaitingUserReview
		s.NextRequired = string(MilestoneUserReviewApproved)
		s.Message = "Waiting for user review approval of the committed AutoByTaste spec."
		return
	}
	s.Status = AutoByTastetatusActive
	s.Blocked = true
	for _, milestone := range brainstormingMilestones {
		if !s.MilestoneComplete(milestone) {
			s.NextRequired = string(milestone)
			return
		}
	}
}

var implementationIntentPattern = regexp.MustCompile(`(?i)(i['’]?ll|i will|let me|now)\s+(implement|edit|modify|create|write code|patch|scaffold|build)|```diff|git apply|cat >|apply_patch`)

func (s AutoByTastetate) CheckAssistantText(text string) AutoByTasteBlockResult {
	if !s.IsActive() || !s.Blocked || strings.TrimSpace(text) == "" {
		return AutoByTasteBlockResult{}
	}
	if implementationIntentPattern.MatchString(text) {
		return AutoByTasteBlockResult{
			Blocked:      true,
			Reason:       "AutoByTaste_gate_active",
			Message:      "Implementation is blocked by the active brainstorming AutoByTaste gate.",
			NextRequired: s.NextRequired,
		}
	}
	return AutoByTasteBlockResult{}
}
```

- [x] **Step 4: Run tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run 'TestAutoByTaste' -count=1
```

Expected: PASS.

- [x] **Step 5: Commit runtime state model**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/runtime/AutoByTaste_state.go internal/runtime/AutoByTaste_state_test.go
git commit -m "feat: add runtime AutoByTaste state model"
```

## Task 2: Persist AutoByTaste state with sessions

**Files:**
- Modify: `internal/session/session.go`
- Modify: `internal/session/session_test.go`

- [x] **Step 1: Write failing session persistence test**

Add to `internal/session/session_test.go`:

```go
func TestSessionPersistsAutoByTastetate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	sess := New()
	sess.AutoByTaste = &AutoByTastetate{
		Active:       true,
		Skill:        "brainstorming",
		SourceType:   "bundled",
		SourcePath:   "plugins/AutoByTaste/assets/skills/brainstorming/SKILL.md",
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
	if loaded.AutoByTaste == nil || !loaded.AutoByTaste.Active {
		t.Fatalf("AutoByTaste state not loaded: %+v", loaded.AutoByTaste)
	}
	if loaded.AutoByTaste.Skill != "brainstorming" || !loaded.AutoByTaste.Blocked {
		t.Fatalf("unexpected state: %+v", loaded.AutoByTaste)
	}
}
```

- [x] **Step 2: Run the test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session -run TestSessionPersistsAutoByTastetate -count=1
```

Expected: FAIL because `Session.AutoByTaste` and `session.AutoByTastetate` do not exist.

- [x] **Step 3: Add session-local JSON type and field**

In `internal/session/session.go`, add a session-local type near other session metadata types:

```go
type AutoByTastetate struct {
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
AutoByTaste *AutoByTastetate `json:"AutoByTaste,omitempty"`
```

- [x] **Step 4: Include AutoByTaste in meta render/parse**

Update the session meta struct used by `renderJSONL`, `parseJSONL`, and `parseLegacyJSON` to include:

```go
AutoByTaste *AutoByTastetate `json:"AutoByTaste,omitempty"`
```

When rendering metadata, set `AutoByTaste: s.AutoByTaste`. When parsing metadata, assign `sess.AutoByTaste = meta.AutoByTaste`.

- [x] **Step 5: Run session tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session -run 'TestSessionPersistsAutoByTastetate|TestSession' -count=1
```

Expected: PASS.

- [x] **Step 6: Commit session persistence**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/session/session.go internal/session/session_test.go
git commit -m "feat: persist AutoByTaste session state"
```

## Task 3: Bridge runtime AutoByTaste state to session state

**Files:**
- Modify: `internal/runtime/AutoByTaste_state.go`
- Modify: `internal/runtime/AutoByTaste_state_test.go`
- Modify: `internal/runtime/conversation.go`

- [x] **Step 1: Write failing conversion tests**

Add to `internal/runtime/AutoByTaste_state_test.go`:

```go
func TestAutoByTastetateSessionRoundTrip(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	state.MarkMilestone(MilestoneContextExplored)
	persisted := state.ToSessionState()
	loaded := AutoByTastetateFromSession(persisted)
	if loaded.Skill != state.Skill || loaded.Gate != state.Gate {
		t.Fatalf("round trip mismatch: %+v vs %+v", loaded, state)
	}
	if !loaded.MilestoneComplete(MilestoneContextExplored) {
		t.Fatalf("milestone did not round trip")
	}
}
```

- [x] **Step 2: Run the test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run TestAutoByTastetateSessionRoundTrip -count=1
```

Expected: FAIL because conversion functions do not exist.

- [x] **Step 3: Implement conversion helpers**

In `internal/runtime/AutoByTaste_state.go`, import the session package with alias and add:

```go
import sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"

func (s AutoByTastetate) ToSessionState() *sessionpkg.AutoByTastetate {
	milestones := map[string]bool{}
	for key, value := range s.Milestones {
		milestones[string(key)] = value
	}
	return &sessionpkg.AutoByTastetate{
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

func AutoByTastetateFromSession(in *sessionpkg.AutoByTastetate) AutoByTastetate {
	if in == nil {
		return AutoByTastetate{Status: AutoByTastetatusInactive}
	}
	milestones := map[AutoByTasteMilestone]bool{}
	for key, value := range in.Milestones {
		milestones[AutoByTasteMilestone(key)] = value
	}
	return AutoByTastetate{
		Active:         in.Active,
		Skill:          in.Skill,
		SourceType:     AutoByTasteourceType(in.SourceType),
		SourcePath:     in.SourcePath,
		Gate:           AutoByTasteGate(in.Gate),
		Status:         AutoByTastetatus(in.Status),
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

- [x] **Step 4: Add runtime accessors that update session state**

In `internal/runtime/conversation.go`, add methods near other runtime getters/setters:

```go
func (r *ConversationRuntime) AutoByTastetate() AutoByTastetate {
	if r == nil || r.session == nil {
		return AutoByTastetate{Status: AutoByTastetatusInactive}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return AutoByTastetateFromSession(r.session.AutoByTaste)
}

func (r *ConversationRuntime) SetAutoByTastetate(state AutoByTastetate) {
	if r == nil || r.session == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.session.AutoByTaste = state.ToSessionState()
}

func (r *ConversationRuntime) MarkAutoByTasteMilestone(milestone AutoByTasteMilestone) AutoByTastetate {
	if r == nil || r.session == nil {
		return AutoByTastetate{Status: AutoByTastetatusInactive}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	state := AutoByTastetateFromSession(r.session.AutoByTaste)
	state.MarkMilestone(milestone)
	r.session.AutoByTaste = state.ToSessionState()
	return state
}
```

- [x] **Step 5: Run tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime ./internal/session -run 'TestAutoByTaste|TestSessionPersistsAutoByTastetate' -count=1
```

Expected: PASS.

- [x] **Step 6: Commit runtime/session bridge**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/runtime/AutoByTaste_state.go internal/runtime/AutoByTaste_state_test.go internal/runtime/conversation.go
git commit -m "feat: bridge AutoByTaste state into runtime sessions"
```

## Task 4: Plugin metadata and `/AutoByTaste` command status/activation

**Files:**
- Modify: `plugins/AutoByTaste/tools/AutoByTaste.py`
- Modify: `internal/commands/slash_commands.go`
- Modify: `internal/commands/slash_commands_test.go`

- [x] **Step 1: Write failing command tests**

Add tests to `internal/commands/slash_commands_test.go` using existing command registry test helpers. The tests should assert:

```go
func TestAutoByTastePayloadStatus(t *testing.T) {
	payload, err := AutoByTastePayloadFromText("status")
	if err != nil {
		t.Fatalf("payload: %v", err)
	}
	if !strings.Contains(payload, `"action":"status"`) {
		t.Fatalf("payload = %s", payload)
	}
}

func TestAutoByTasteRunBrainstormingActivatesRuntimeGate(t *testing.T) {
	sess := session.New()
	rt := runtime.NewConversationRuntime(sess, nil, runtime.NewToolExecutor(t.TempDir()))
	ctx := &CommandContext{
		CWD: t.TempDir(),
		ActiveRuntime: func() *runtime.ConversationRuntime { return rt },
	}
	reg := NewCommandRegistry(ctx)
	_, err := reg.handleAutoByTaste("run brainstorming", ctx)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	state := rt.AutoByTastetate()
	if state.Skill != "brainstorming" || !state.Blocked {
		t.Fatalf("state not active: %+v", state)
	}
}
```

If the existing constructor signature differs, adapt the test to the current `NewConversationRuntime` signature and keep the assertions identical.

- [x] **Step 2: Run command tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/commands -run 'TestAutoByTastePayloadStatus|TestAutoByTasteRunBrainstormingActivatesRuntimeGate' -count=1
```

Expected: FAIL because `status` is not parsed and activation is not wired.

- [x] **Step 3: Add plugin metadata**

In `plugins/AutoByTaste/tools/AutoByTaste.py`, add helpers:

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

- [x] **Step 4: Parse `status` and activate runtime state in slash command**

In `AutoByTastePayloadFromText`, add:

```go
case "status":
	payload := map[string]interface{}{"action": "status"}
	applyGSDArgs(payload, fields[1:], "")
	return marshalPluginPayload(payload)
```

In `handleAutoByTaste`, after successful plugin execution, detect `run brainstorming` from parsed fields or payload and activate runtime state:

```go
if AutoByTasteRunActivatesBrainstorming(args) && ctx != nil && ctx.ActiveRuntime != nil {
	rt := ctx.ActiveRuntime()
	if rt != nil {
		state := runtime.NewBundledBrainstormingAutoByTastetate()
		rt.SetAutoByTastetate(state)
	}
}
```

Add helper:

```go
func AutoByTasteRunActivatesBrainstorming(args string) bool {
	fields, err := shellFields(strings.TrimSpace(args))
	if err != nil || len(fields) < 2 {
		return false
	}
	action := strings.ToLower(fields[0])
	return (action == "run" || action == "use" || action == "skill") && strings.EqualFold(fields[1], "brainstorming")
}
```

- [x] **Step 5: Run command and plugin smoke tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/commands -run 'TestAutoByTaste' -count=1
python3 plugins/AutoByTaste/tools/AutoByTaste.py <<<'{"action":"list","max_results":3}'
python3 plugins/AutoByTaste/tools/AutoByTaste.py <<<'{"action":"status"}'
```

Expected: Go tests PASS. Python JSON includes `source_type`, `runtime_gated`, and `gated_skills`.

- [x] **Step 6: Commit plugin and command activation**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add plugins/AutoByTaste/tools/AutoByTaste.py internal/commands/slash_commands.go internal/commands/slash_commands_test.go
git commit -m "feat: activate bundled AutoByTaste gates from slash command"
```

## Task 5: Gate blocking for tools, slash commands, and assistant text

**Files:**
- Modify: `internal/runtime/tool_executor.go`
- Modify: `internal/runtime/conversation.go`
- Modify: `internal/runtime/tool_executor_test.go`
- Modify: `internal/runtime/conversation_test.go`
- Modify: `internal/commands/slash_commands.go`
- Modify: `internal/commands/slash_commands_test.go`

- [x] **Step 1: Write failing runtime blocking tests**

Add to `internal/runtime/tool_executor_test.go`:

```go
func TestAutoByTasteGateBlocksImplementationTool(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	result := state.CheckToolAllowed("write_file", `{"path":"internal/runtime/foo.go","content":"package runtime"}`)
	if !result.Blocked {
		t.Fatalf("write_file should be blocked")
	}
}

func TestAutoByTasteGateAllowsSpecWrite(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	result := state.CheckToolAllowed("write_file", `{"path":"docs/AutoByTaste/specs/2026-05-08-demo-design.md","content":"# Demo"}`)
	if result.Blocked {
		t.Fatalf("spec write should be allowed: %+v", result)
	}
}
```

Add to `internal/runtime/conversation_test.go`:

```go
func TestAutoByTasteAssistantPreflightBlocksImplementation(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	blocked := state.CheckAssistantText("I will implement this by editing the runtime now.")
	if !blocked.Blocked {
		t.Fatalf("assistant implementation text should be blocked")
	}
}
```

- [x] **Step 2: Run tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run 'TestAutoByTasteGate|TestAutoByTasteAssistant' -count=1
```

Expected: FAIL because `CheckToolAllowed` does not exist.

- [x] **Step 3: Add tool policy to `AutoByTaste_state.go`**

Add:

```go
func (s AutoByTastetate) CheckToolAllowed(toolName, input string) AutoByTasteBlockResult {
	if !s.IsActive() || !s.Blocked {
		return AutoByTasteBlockResult{}
	}
	name := strings.ToLower(strings.TrimSpace(toolName))
	if isAllowedBrainstormingTool(name, input) {
		return AutoByTasteBlockResult{}
	}
	if isImplementationTool(name) {
		return AutoByTasteBlockResult{
			Blocked:      true,
			Reason:       "AutoByTaste_gate_active",
			Message:      "Tool execution is blocked by the active brainstorming AutoByTaste gate.",
			NextRequired: s.NextRequired,
		}
	}
	return AutoByTasteBlockResult{}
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
		return strings.Contains(input, "docs/AutoByTaste/specs/") && strings.Contains(input, "-design.md")
	}
	if name == "bash" {
		lower := strings.ToLower(input)
		return strings.Contains(lower, "git commit") && strings.Contains(lower, "docs/AutoByTaste/specs/")
	}
	return false
}
```

- [x] **Step 4: Wire checks into runtime tool execution path**

Add a gate-aware wrapper in `ConversationRuntime` before model tool calls are executed. If direct wrapping is easiest, introduce a small `AutoByTasteGateToolExecutor` in `conversation.go` when constructing or using `r.toolExecutor`:

```go
type AutoByTasteGateToolExecutor struct {
	base  ToolExecutor
	state func() AutoByTastetate
}

func (e AutoByTasteGateToolExecutor) Execute(ctx context.Context, toolName string, input string) (string, error) {
	if result := e.state().CheckToolAllowed(toolName, input); result.Blocked {
		data, _ := json.Marshal(result)
		return string(data), fmt.Errorf(result.Message)
	}
	return e.base.Execute(ctx, toolName, input)
}
```

Use this wrapper only for conversation runtime tool execution so standalone `NewToolExecutor` callers still work unless explicitly gated.

- [x] **Step 5: Add slash command blocking helper**

In `internal/commands/slash_commands.go`, add early command blocking in `Execute` or equivalent command dispatch:

```go
func commandBlockedByAutoByTasteGate(commandName string, ctx *CommandContext) (string, bool) {
	if ctx == nil || ctx.ActiveRuntime == nil {
		return "", false
	}
	state := ctx.ActiveRuntime().AutoByTastetate()
	result := state.CheckToolAllowed(commandNameToGateTool(commandName), "")
	if !result.Blocked {
		return "", false
	}
	return fmt.Sprintf("AutoByTaste gate blocked /%s: %s Next required: %s", commandName, result.Message, result.NextRequired), true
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

- [x] **Step 6: Run runtime and command blocking tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime ./internal/commands -run 'TestAutoByTaste|TestCommand' -count=1
```

Expected: PASS for AutoByTaste-related tests.

- [x] **Step 7: Commit gate blocking**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/runtime/AutoByTaste_state.go internal/runtime/tool_executor.go internal/runtime/conversation.go internal/runtime/tool_executor_test.go internal/runtime/conversation_test.go internal/commands/slash_commands.go internal/commands/slash_commands_test.go
git commit -m "feat: block implementation during AutoByTaste gates"
```

## Task 6: Milestone inference for spec writes, commits, and user approval

**Files:**
- Modify: `internal/runtime/AutoByTaste_state.go`
- Modify: `internal/runtime/AutoByTaste_state_test.go`
- Modify: `internal/runtime/conversation.go`
- Modify: `internal/runtime/tool_executor.go`

- [x] **Step 1: Write failing inference tests**

Add to `internal/runtime/AutoByTaste_state_test.go`:

```go
func TestAutoByTasteInfersSpecWrite(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	state.InferFromToolResult("write_file", `{"path":"docs/AutoByTaste/specs/2026-05-08-demo-design.md"}`, "")
	if !state.MilestoneComplete(MilestoneSpecWritten) {
		t.Fatalf("spec write not inferred")
	}
	if state.SpecPath != "docs/AutoByTaste/specs/2026-05-08-demo-design.md" {
		t.Fatalf("spec path = %q", state.SpecPath)
	}
}

func TestAutoByTasteInfersUserApprovalAfterSpecCommit(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	state.MarkMilestone(MilestoneSpecWritten)
	state.MarkMilestone(MilestoneSpecCommitted)
	state.MarkMilestone(MilestoneSpecSelfReviewed)
	if !state.InferFromUserText("approved, proceed") {
		t.Fatalf("approval should be inferred")
	}
	if state.Status != AutoByTastetatusCleared {
		t.Fatalf("status = %q", state.Status)
	}
}
```

- [x] **Step 2: Run tests and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run 'TestAutoByTasteInfers' -count=1
```

Expected: FAIL because inference methods do not exist.

- [x] **Step 3: Implement inference methods**

Add to `internal/runtime/AutoByTaste_state.go`:

```go
func (s *AutoByTastetate) InferFromToolResult(toolName, input, output string) bool {
	if s == nil || s.Gate != AutoByTasteGateBrainstorming {
		return false
	}
	combined := input + "\n" + output
	path := extractAutoByTastepecPath(combined)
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

func (s *AutoByTastetate) InferFromUserText(text string) bool {
	if s == nil || s.Gate != AutoByTasteGateBrainstorming {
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

func extractAutoByTastepecPath(text string) string {
	re := regexp.MustCompile(`docs/AutoByTaste/specs/[0-9]{4}-[0-9]{2}-[0-9]{2}-[^\s"']+-design\.md`)
	return re.FindString(text)
}
```

- [x] **Step 4: Wire inference after tool calls and user input**

In the runtime tool execution wrapper, after successful allowed execution, call `InferFromToolResult` on a copy of the state and persist it with `SetAutoByTastetate`.

In `RunTurn` or the earliest user-turn entry point, call `InferFromUserText(input)` and persist state before model request. Keep this conservative: inference should only clear gates after spec write, commit, and self-review milestones exist.

- [x] **Step 5: Run inference tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/runtime -run 'TestAutoByTaste' -count=1
```

Expected: PASS.

- [x] **Step 6: Commit milestone inference**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add internal/runtime/AutoByTaste_state.go internal/runtime/AutoByTaste_state_test.go /Users/dev/autobytaste/taste-code/go/internal/runtime/conversation.go /Users/dev/autobytaste/taste-code/go/internal/runtime/tool_executor.go
git commit -m "feat: infer AutoByTaste gate milestones"
```

## Task 7: Web API status and streaming events

**Files:**
- Modify: `internal/webui/server.go`
- Modify: `internal/webui/server_test.go`
- Modify: `internal/types/stream_event.go` or existing event file if stream event kinds live elsewhere

- [x] **Step 1: Write failing Web API test**

Add to `internal/webui/server_test.go`:

```go
func TestSessionIncludesAutoByTastetatus(t *testing.T) {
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
	if !strings.Contains(rr.Body.String(), `"AutoByTaste"`) {
		t.Fatalf("response missing AutoByTaste: %s", rr.Body.String())
	}
}
```

Adapt to the existing `server_test.go` helpers if they already build a configured runtime-backed handler.

- [x] **Step 2: Run Web test and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/webui -run TestSessionIncludesAutoByTastetatus -count=1
```

Expected: FAIL because `/api/session` lacks `AutoByTaste`.

- [x] **Step 3: Add AutoByTaste status provider to Web config**

In `internal/webui/server.go`, add to `Config`:

```go
AutoByTastetatus func() runtimepkg.AutoByTastePublicStatus
```

In the session/status response struct, add:

```go
AutoByTaste runtimepkg.AutoByTastePublicStatus `json:"AutoByTaste"`
```

Populate with:

```go
if s.cfg.AutoByTastetatus != nil {
	response.AutoByTaste = s.cfg.AutoByTastetatus()
} else {
	response.AutoByTaste = runtimepkg.AutoByTastetate{}.PublicStatus()
}
```

- [x] **Step 4: Wire config from CLI runtime setup**

In `cmd/tastecode/main.go`, where `webui.Config` is constructed, set:

```go
AutoByTastetatus: func() runtimepkg.AutoByTastePublicStatus {
	if activeRuntime == nil {
		return runtimepkg.AutoByTastetate{}.PublicStatus()
	}
	return activeRuntime.AutoByTastetate().PublicStatus()
},
```

Use the actual active runtime variable names in that function.

- [x] **Step 5: Add stream event kind**

If stream events use typed constants, add `AutoByTaste_state_changed` and include the public status payload when gates activate, milestones change, block, or clear. If the stream already supports generic status events, use that existing event envelope with `kind: "AutoByTaste_state_changed"`.

- [x] **Step 6: Run Web tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/webui /Users/dev/autobytaste/taste-code/go/cmd/tastecode -run 'TestSessionIncludesAutoByTastetatus|TestWeb' -count=1
```

Expected: PASS for targeted tests.

- [x] **Step 7: Commit Web API integration**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add /Users/dev/autobytaste/taste-code/go/internal/webui/server.go /Users/dev/autobytaste/taste-code/go/internal/webui/server_test.go /Users/dev/autobytaste/taste-code/go/cmd/tastecode/main.go /Users/dev/autobytaste/taste-code/go/internal/types/stream_event.go
git commit -m "feat: expose AutoByTaste status in web api"
```

## Task 8: TUI status and `/status` rendering

**Files:**
- Modify: `internal/commands/slash_commands.go`
- Modify: `internal/commands/slash_commands_test.go`
- Modify: `internal/tui/status_bar.go`
- Modify: `internal/tui/status_bar_test.go`
- Modify: `internal/tui/bubble_repl.go`

- [x] **Step 1: Write failing `/status` and `/AutoByTaste status` tests**

Add to `internal/commands/slash_commands_test.go`:

```go
func TestAutoByTastetatusRendersActiveGate(t *testing.T) {
	sess := session.New()
	rt := runtime.NewConversationRuntime(sess, nil, runtime.NewToolExecutor(t.TempDir()))
	rt.SetAutoByTastetate(runtime.NewBundledBrainstormingAutoByTastetate())
	ctx := &CommandContext{ActiveRuntime: func() *runtime.ConversationRuntime { return rt }}
	reg := NewCommandRegistry(ctx)
	out, err := reg.handleAutoByTaste("status", ctx)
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
go test /Users/dev/autobytaste/taste-code/go/internal/commands -run TestAutoByTastetatusRendersActiveGate -count=1
```

Expected: FAIL because status rendering is not implemented.

- [x] **Step 3: Implement `/AutoByTaste status` rendering**

In `handleAutoByTaste`, special-case `status` before plugin invocation:

```go
if strings.EqualFold(strings.TrimSpace(args), "status") {
	if ctx == nil || ctx.ActiveRuntime == nil || ctx.ActiveRuntime() == nil {
		return "AutoByTaste: inactive", nil
	}
	return renderAutoByTastetatus(ctx.ActiveRuntime().AutoByTastetate().PublicStatus()), nil
}
```

Add:

```go
func renderAutoByTastetatus(status runtime.AutoByTastePublicStatus) string {
	if !status.Active || status.Status == runtime.AutoByTastetatusInactive {
		return "AutoByTaste: inactive"
	}
	state := "gate active"
	if status.Status == runtime.AutoByTastetatusAwaitingUserReview {
		state = "awaiting user review"
	}
	if status.Status == runtime.AutoByTastetatusCleared {
		state = "cleared"
	}
	return fmt.Sprintf("AutoByTaste: %s · %s\n  Gate: %s\n  Blocked: %t\n  Next required: %s\n  Spec: %s", status.Skill, state, status.Gate, status.Blocked, status.NextRequired, status.SpecPath)
}
```

- [x] **Step 4: Add TUI badge rendering**

In `internal/tui/status_bar.go`, add a field to the status model if one exists:

```go
AutoByTaste string
```

When rendering, append a compact segment if non-empty:

```go
if strings.TrimSpace(model.AutoByTaste) != "" {
	segments = append(segments, "AutoByTaste: "+model.AutoByTaste)
}
```

In `bubble_repl.go`, populate it from the active runtime status provider or command context.

- [x] **Step 5: Run command and TUI tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/commands /Users/dev/autobytaste/taste-code/go/internal/tui -run 'TestAutoByTaste|TestStatus' -count=1
```

Expected: PASS.

- [x] **Step 6: Commit TUI status**

```bash
cd /Users/dev/autobytaste/taste-code/go
git add /Users/dev/autobytaste/taste-code/go/internal/commands/slash_commands.go /Users/dev/autobytaste/taste-code/go/internal/commands/slash_commands_test.go /Users/dev/autobytaste/taste-code/go/internal/tui/status_bar.go /Users/dev/autobytaste/taste-code/go/internal/tui/status_bar_test.go /Users/dev/autobytaste/taste-code/go/internal/tui/bubble_repl.go
git commit -m "feat: show AutoByTaste gate status in tui"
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
test('RuntimeAutoByTastetatus parses active gate status', () {
  final status = RuntimeAutoByTastetatus.fromJson({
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

test('RuntimeAutoByTastetatus handles missing object as inactive', () {
  final status = RuntimeAutoByTastetatus.fromJson(null);
  expect(status.active, isFalse);
  expect(status.label, 'AutoByTaste inactive');
});
```

- [x] **Step 2: Run Flutter test and verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name RuntimeAutoByTastetatus
```

Expected: FAIL because `RuntimeAutoByTastetatus` does not exist.

- [x] **Step 3: Implement Dart runtime model**

In `runtime_models.dart`, add:

```dart
class RuntimeAutoByTastetatus {
  const RuntimeAutoByTastetatus({
    required this.active,
    required this.skill,
    required this.gate,
    required this.status,
    required this.nextRequired,
    required this.blocked,
    required this.specPath,
    required this.message,
  });

  factory RuntimeAutoByTastetatus.fromJson(Object? json) {
    if (json is! Map) {
      return const RuntimeAutoByTastetatus.inactive();
    }
    return RuntimeAutoByTastetatus(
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

  const RuntimeAutoByTastetatus.inactive()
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
      return 'AutoByTaste inactive';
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

Add `RuntimeAutoByTastetatus AutoByTaste` to the existing runtime context/session model that parses `/api/session`, defaulting to inactive.

- [x] **Step 4: Render the UI indicator**

In the conversation/runtime chrome, add a small badge when `status.AutoByTaste.active` is true:

```dart
Widget AutoByTasteBadge(RuntimeAutoByTastetatus status) {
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
      child: Text('AutoByTaste: ${status.label}'),
    ),
  );
}
```

Use existing app theme colors if equivalent helpers are already present.

- [x] **Step 5: Run Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name RuntimeAutoByTastetatus
```

Expected: PASS.

- [x] **Step 6: Commit Flutter model and badge**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/main.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: show AutoByTaste gate status in flutter"
```

## Task 10: End-to-end verification and docs touch-up

**Files:**
- Modify: `go/README.md`
- Modify: `docs/AutoByTaste/specs/2026-05-08-runtime-AutoByTaste-gates-design.md` only if implementation clarifies a name without changing scope

- [x] **Step 1: Add README usage snippet**

In `go/README.md`, add a short subsection near slash commands or plugin/skill loading:

```markdown
### AutoByTaste workflow gates

Bundled AutoByTaste can be loaded with `/AutoByTaste`. The first runtime-gated workflow is brainstorming:

```sh
/AutoByTaste run brainstorming
/AutoByTaste status
```

While the brainstorming gate is active, implementation actions are blocked until the design spec is written, committed, self-reviewed, and approved for the `writing-plans` handoff.
```
```

- [x] **Step 2: Run Go targeted tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/runtime /Users/dev/autobytaste/taste-code/go/internal/session /Users/dev/autobytaste/taste-code/go/internal/commands /Users/dev/autobytaste/taste-code/go/internal/webui /Users/dev/autobytaste/taste-code/go/internal/tui /Users/dev/autobytaste/taste-code/go/cmd/tastecode -run 'AutoByTaste|SessionIncludesAutoByTaste|Status' -count=1
```

Expected: PASS.

- [x] **Step 3: Run broader Go tests for touched packages**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test /Users/dev/autobytaste/taste-code/go/internal/runtime /Users/dev/autobytaste/taste-code/go/internal/session /Users/dev/autobytaste/taste-code/go/internal/commands /Users/dev/autobytaste/taste-code/go/internal/webui /Users/dev/autobytaste/taste-code/go/internal/tui /Users/dev/autobytaste/taste-code/go/cmd/tastecode
```

Expected: PASS.

- [x] **Step 4: Run Flutter targeted tests**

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
/AutoByTaste run brainstorming
/AutoByTaste status
/status
```

Expected: status shows `AutoByTaste: brainstorming · gate active`, blocked is true, and next required milestone is visible.

- [ ] **Step 6: Manual Web API smoke test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go run /Users/dev/autobytaste/taste-code/go/cmd/tastecode web
curl -s http://127.0.0.1:8765/api/session | jq '.AutoByTaste'
```

Expected: JSON contains an object with `active`, `status`, `blocked`, and `next_required` fields. If no gate is active, `status` is `inactive`.

- [x] **Step 7: Final commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/README.md /Users/dev/autobytaste/taste-code/go/docs/AutoByTaste/specs/2026-05-08-runtime-AutoByTaste-gates-design.md
git commit -m "docs: document AutoByTaste workflow gates"
```

## Self-review

**Spec coverage:** This plan covers bundled discovery/loading metadata, runtime-owned state, brainstorming gate activation, deterministic blocking, assistant preflight, milestone inference, session persistence, TUI status, Web API status/events, Flutter parsing/rendering, error handling, and tests.

**Completeness scan:** The plan avoids vague instructions. Each task names exact files, commands, expected results, and concrete code shapes.

**Type consistency:** Go state names are consistently `AutoByTastetate`, `AutoByTastePublicStatus`, `AutoByTasteMilestone`, and `AutoByTastetatus`. JSON field names match the spec: `source_type`, `source_path`, `next_required`, `spec_path`, and `spec_commit`. Dart field names map directly to those JSON names.
