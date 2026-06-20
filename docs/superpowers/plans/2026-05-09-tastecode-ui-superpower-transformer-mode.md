# TasteCode UI AutoByTaste Transformer Mode Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a AutoByTaste-native Transformer mode that starts from `/AutoByTaste transformer "requirement"`, auto-clears the final spec-review gate after spec commit/self-review, continues toward planning, and surfaces Transformer status in `tastecode_ui` without using GSD.

**Architecture:** Extend the existing AutoByTaste state model with mode/stage metadata, add Transformer construction and auto-clear logic in runtime and gateway state machines, add AutoByTaste plugin actions for workflow payloads, wire slash command activation, and parse/render the new fields in Flutter UI. Preserve normal brainstorming behavior by keeping auto-clear disabled unless mode is `transformer`.

**Tech Stack:** Go runtime/commands/gateway/session tests, Python bundled plugin tool, Flutter/Dart UI models and widget tests.

---

## File structure

- Modify: `go/internal/runtime/AutoByTaste_state.go`
  - Add `AutoByTasteMode`, `AutoByTasteWorkflowStage`, state fields, `NewTransformerAutoByTastetate`, auto-clear logic, and session serialization.
- Modify: `go/internal/runtime/AutoByTaste_state_test.go`
  - Add TDD tests for Transformer constructor, auto-clear, normal gate behavior, and session round-trip.
- Modify: `go/internal/session/session.go`
  - Add persisted state fields: `mode`, `requirement`, `auto_clear_spec_gate`, `workflow_stage`, `selected_skills`.
- Modify: `go/internal/session/session_test.go`
  - Add JSONL round-trip coverage for new AutoByTaste fields.
- Modify: `go/plugins/AutoByTaste/tools/AutoByTaste.py`
  - Add `transformer`, `transform`, and `auto` actions that return a structured workflow payload and prompt.
- Modify: `go/internal/commands/slash_commands.go`
  - Parse Transformer subcommands, activate `NewTransformerAutoByTastetate(requirement)`, update status rendering.
- Modify: `go/internal/commands/slash_commands_test.go`
  - Add slash parser and activation tests for `/AutoByTaste transformer`, `/AutoByTaste transform`, and `/AutoByTaste auto`.
- Modify: `go/internal/gateway/types.go`
  - Add Transformer metadata to `AutoByTasteProjectState`.
- Modify: `go/internal/gateway/AutoByTaste_service.go`
  - Add `AutoByTasteRunRequest.Mode`, initialize Transformer project state, and auto-clear project gate.
- Modify: `go/internal/gateway/AutoByTaste_service_test.go`
  - Add service-level Transformer auto-clear tests.
- Modify: `go/internal/gateway/server_AutoByTaste_test.go`
  - Add HTTP start test for Transformer mode payload.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Parse `mode`, `requirement`, `auto_clear_spec_gate`, `workflow_stage`, and `selected_skills` on `ProjectAutoByTastetate` and `RuntimeAutoByTastetatus`.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart`
  - Render Transformer mode/stage/policy and adjust final-review copy.
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add model parsing tests.
- Modify: `clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart`
  - Add UI rendering test for Transformer state.

---

### Task 1: Runtime state fields and constructor

**Files:**
- Modify: `go/internal/runtime/AutoByTaste_state.go`
- Test: `go/internal/runtime/AutoByTaste_state_test.go`

- [ ] **Step 1: Add failing test for Transformer constructor**

Append this test to `go/internal/runtime/AutoByTaste_state_test.go`:

```go
func TestNewTransformerAutoByTastetate(t *testing.T) {
	state := NewTransformerAutoByTastetate(" build pairing recovery ")
	if !state.IsActive() {
		t.Fatalf("transformer state should be active")
	}
	if state.Mode != AutoByTasteModeTransformer {
		t.Fatalf("mode = %q", state.Mode)
	}
	if state.Requirement != "build pairing recovery" {
		t.Fatalf("requirement = %q", state.Requirement)
	}
	if !state.AutoClearSpecGate {
		t.Fatalf("AutoClearSpecGate should be true")
	}
	if state.WorkflowStage != AutoByTastetageSpec {
		t.Fatalf("workflow stage = %q", state.WorkflowStage)
	}
	if state.Skill != "brainstorming" || state.Gate != AutoByTasteGateBrainstorming {
		t.Fatalf("unexpected skill/gate: %q %q", state.Skill, state.Gate)
	}
	if len(state.SelectedSkills) == 0 {
		t.Fatalf("selected skills should be populated")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run TestNewTransformerAutoByTastetate -count=1
```

Expected: FAIL with undefined identifiers such as `NewTransformerAutoByTastetate`, `AutoByTasteModeTransformer`, and `AutoByTastetageSpec`.

- [ ] **Step 3: Add runtime mode/stage types and fields**

In `go/internal/runtime/AutoByTaste_state.go`, after existing type declarations:

```go
type AutoByTasteourceType string

type AutoByTasteGate string

type AutoByTastetatus string

type AutoByTasteMilestone string

type AutoByTasteMode string

type AutoByTasteWorkflowStage string
```

Add constants inside the existing `const` block:

```go
	AutoByTasteModeSkill       AutoByTasteMode = "skill"
	AutoByTasteModeTransformer AutoByTasteMode = "transformer"

	AutoByTastetageSpec           AutoByTasteWorkflowStage = "spec"
	AutoByTastetagePlanning       AutoByTasteWorkflowStage = "planning"
	AutoByTastetageImplementation AutoByTasteWorkflowStage = "implementation"
	AutoByTastetageReview         AutoByTasteWorkflowStage = "review"
	AutoByTastetageDebugging      AutoByTasteWorkflowStage = "debugging"
	AutoByTastetageVerification   AutoByTasteWorkflowStage = "verification"
	AutoByTastetageFinished       AutoByTasteWorkflowStage = "finished"
```

Add fields to `AutoByTastetate` after `Gate`:

```go
	Mode              AutoByTasteMode          `json:"mode,omitempty"`
	Requirement       string                  `json:"requirement,omitempty"`
	AutoClearSpecGate bool                    `json:"auto_clear_spec_gate,omitempty"`
	WorkflowStage     AutoByTasteWorkflowStage `json:"workflow_stage,omitempty"`
	SelectedSkills    []string                `json:"selected_skills,omitempty"`
```

- [ ] **Step 4: Add Transformer constructor**

Add this function below `NewBundledBrainstormingAutoByTastetate`:

```go
func NewTransformerAutoByTastetate(requirement string) AutoByTastetate {
	state := NewBundledBrainstormingAutoByTastetate()
	state.Mode = AutoByTasteModeTransformer
	state.Requirement = strings.TrimSpace(requirement)
	state.AutoClearSpecGate = true
	state.WorkflowStage = AutoByTastetageSpec
	state.SelectedSkills = []string{
		"using-AutoByTaste",
		"brainstorming",
		"writing-plans",
		"test-driven-development",
		"requesting-code-review",
		"receiving-code-review",
		"systematic-debugging",
		"verification-before-completion",
		"finishing-a-development-branch",
	}
	state.Message = "Transformer mode active; the final spec-review gate will auto-clear after spec commit and self-review."
	return state
}
```

- [ ] **Step 5: Run constructor test to verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run TestNewTransformerAutoByTastetate -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit runtime constructor change**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/runtime/AutoByTaste_state.go go/internal/runtime/AutoByTaste_state_test.go
git commit -m "feat: add AutoByTaste transformer runtime state"
```

---

### Task 2: Runtime auto-clear and session persistence

**Files:**
- Modify: `go/internal/runtime/AutoByTaste_state.go`
- Modify: `go/internal/session/session.go`
- Test: `go/internal/runtime/AutoByTaste_state_test.go`
- Test: `go/internal/session/session_test.go`

- [ ] **Step 1: Add failing auto-clear test**

Append to `go/internal/runtime/AutoByTaste_state_test.go`:

```go
func TestTransformerAutoClearsAfterSpecCommitAndSelfReview(t *testing.T) {
	state := NewTransformerAutoByTastetate("build thing")
	state.MarkMilestone(MilestoneSpecWritten)
	state.MarkMilestone(MilestoneSpecCommitted)
	state.MarkMilestone(MilestoneSpecSelfReviewed)

	if state.Status != AutoByTastetatusCleared {
		t.Fatalf("status = %q", state.Status)
	}
	if state.Blocked {
		t.Fatalf("transformer gate should be unblocked")
	}
	if !state.MilestoneComplete(MilestoneUserReviewApproved) {
		t.Fatalf("user review should be auto-approved")
	}
	if !state.MilestoneComplete(MilestoneWritingPlansReady) {
		t.Fatalf("writing plans should be ready")
	}
	if state.WorkflowStage != AutoByTastetagePlanning {
		t.Fatalf("workflow stage = %q", state.WorkflowStage)
	}
}
```

- [ ] **Step 2: Add normal brainstorming regression test**

Append to `go/internal/runtime/AutoByTaste_state_test.go`:

```go
func TestNormalBrainstormingStillWaitsForUserReview(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	state.MarkMilestone(MilestoneSpecWritten)
	state.MarkMilestone(MilestoneSpecCommitted)
	state.MarkMilestone(MilestoneSpecSelfReviewed)

	if state.Status != AutoByTastetatusAwaitingUserReview {
		t.Fatalf("status = %q", state.Status)
	}
	if !state.Blocked {
		t.Fatalf("normal brainstorming should still be blocked")
	}
	if state.MilestoneComplete(MilestoneUserReviewApproved) {
		t.Fatalf("normal brainstorming must not auto-approve user review")
	}
}
```

- [ ] **Step 3: Run tests to verify auto-clear fails and normal behavior passes or remains unchanged**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -run 'TestTransformerAutoClearsAfterSpecCommitAndSelfReview|TestNormalBrainstormingStillWaitsForUserReview' -count=1
```

Expected: Transformer test FAILS because auto-clear is not implemented. Normal brainstorming test should PASS.

- [ ] **Step 4: Implement Transformer auto-clear**

In `go/internal/runtime/AutoByTaste_state.go`, add this helper above `recomputeBrainstormingGate`:

```go
func (s AutoByTastetate) transformerSpecReadyForAutoClear() bool {
	return s.Mode == AutoByTasteModeTransformer &&
		s.AutoClearSpecGate &&
		s.MilestoneComplete(MilestoneSpecWritten) &&
		s.MilestoneComplete(MilestoneSpecCommitted) &&
		s.MilestoneComplete(MilestoneSpecSelfReviewed)
}
```

At the start of `recomputeBrainstormingGate`, immediately after the gate check, add:

```go
	if s.transformerSpecReadyForAutoClear() {
		if s.Milestones == nil {
			s.Milestones = map[AutoByTasteMilestone]bool{}
		}
		s.Milestones[MilestoneUserReviewApproved] = true
		s.Milestones[MilestoneWritingPlansReady] = true
		s.Status = AutoByTastetatusCleared
		s.Blocked = false
		s.NextRequired = string(MilestoneWritingPlansReady)
		s.WorkflowStage = AutoByTastetagePlanning
		s.Message = "Transformer mode auto-cleared the spec gate; writing-plans is allowed."
		return
	}
```

- [ ] **Step 5: Add session persistence fields**

In `go/internal/session/session.go`, add fields to `type AutoByTastetate` after `Gate`:

```go
	Mode              string   `json:"mode,omitempty"`
	Requirement       string   `json:"requirement,omitempty"`
	AutoClearSpecGate bool     `json:"auto_clear_spec_gate,omitempty"`
	WorkflowStage     string   `json:"workflow_stage,omitempty"`
	SelectedSkills    []string `json:"selected_skills,omitempty"`
```

In `copyAutoByTastetate`, after copying milestones, copy the selected skills slice:

```go
	if in.SelectedSkills != nil {
		out.SelectedSkills = append([]string(nil), in.SelectedSkills...)
	}
```

- [ ] **Step 6: Map runtime fields to and from session**

In `go/internal/runtime/AutoByTaste_state.go`, update `ToSessionState()` return literal with:

```go
		Mode:              string(s.Mode),
		Requirement:       s.Requirement,
		AutoClearSpecGate: s.AutoClearSpecGate,
		WorkflowStage:     string(s.WorkflowStage),
		SelectedSkills:    append([]string(nil), s.SelectedSkills...),
```

Update `AutoByTastetateFromSession` return literal with:

```go
		Mode:              AutoByTasteMode(in.Mode),
		Requirement:       in.Requirement,
		AutoClearSpecGate: in.AutoClearSpecGate,
		WorkflowStage:     AutoByTasteWorkflowStage(in.WorkflowStage),
		SelectedSkills:    append([]string(nil), in.SelectedSkills...),
```

- [ ] **Step 7: Add runtime session round-trip test**

Append to `go/internal/runtime/AutoByTaste_state_test.go`:

```go
func TestTransformerAutoByTastetateSessionRoundTrip(t *testing.T) {
	state := NewTransformerAutoByTastetate("build transformer")
	state.MarkMilestone(MilestoneContextExplored)
	loaded := AutoByTastetateFromSession(state.ToSessionState())

	if loaded.Mode != AutoByTasteModeTransformer {
		t.Fatalf("mode = %q", loaded.Mode)
	}
	if loaded.Requirement != "build transformer" {
		t.Fatalf("requirement = %q", loaded.Requirement)
	}
	if !loaded.AutoClearSpecGate {
		t.Fatalf("auto-clear flag lost")
	}
	if loaded.WorkflowStage != AutoByTastetageSpec {
		t.Fatalf("workflow stage = %q", loaded.WorkflowStage)
	}
	if len(loaded.SelectedSkills) != len(state.SelectedSkills) {
		t.Fatalf("selected skills length = %d", len(loaded.SelectedSkills))
	}
	if !loaded.MilestoneComplete(MilestoneContextExplored) {
		t.Fatalf("milestone lost")
	}
}
```

- [ ] **Step 8: Run runtime tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime -count=1
```

Expected: PASS.

- [ ] **Step 9: Run session tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/session -count=1
```

Expected: PASS.

- [ ] **Step 10: Commit runtime auto-clear and persistence**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/runtime/AutoByTaste_state.go go/internal/runtime/AutoByTaste_state_test.go go/internal/session/session.go go/internal/session/session_test.go
git commit -m "feat: auto-clear transformer AutoByTaste spec gate"
```

---

### Task 3: AutoByTaste plugin Transformer action

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/AutoByTaste.py`

- [ ] **Step 1: Manually verify current action fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste
printf '{"action":"transformer","args":"build pairing recovery"}' | python3 tools/AutoByTaste.py
```

Expected: JSON with `ok: false` and `unknown action: transformer`.

- [ ] **Step 2: Add Transformer workflow constants and builder**

In `go/plugins/AutoByTaste/tools/AutoByTaste.py`, after `GATED_SKILLS`, add:

```python
TRANSFORMER_SKILLS = [
    "using-AutoByTaste",
    "brainstorming",
    "writing-plans",
    "test-driven-development",
    "requesting-code-review",
    "receiving-code-review",
    "systematic-debugging",
    "verification-before-completion",
    "finishing-a-development-branch",
]
```

After `run_prompt`, add:

```python
def transformer_workflow(args: str) -> dict:
    requirement = re.sub(r"\s+", " ", str(args or "")).strip()
    prompt = "\n".join(
        [
            "Start AutoByTaste Transformer mode for this requirement.",
            "",
            f"Requirement: {requirement or '[missing requirement]'}",
            "",
            "Policy:",
            "- Do not use GSD, ROADMAP.md, /gsd, /automation, or /autonomous for this workflow.",
            "- Use bundled AutoByTaste skills in sequence: spec, plan, TDD implementation, review, debug if needed, verification, finish.",
            "- Ask the user only for clarification blockers, destructive actions, credentials, payments, deployment, or irreversible operations.",
            "- After the spec is written, committed, and self-reviewed, Transformer mode auto-clears the final spec-review gate.",
            "- Verification before completion is required.",
        ]
    )
    return {
        "type": "AutoByTaste_transformer",
        "requirement": requirement,
        "mode": "transformer",
        "auto_clear_spec_gate": True,
        "skills": TRANSFORMER_SKILLS,
        "policy": {
            "use_gsd": False,
            "ask_user_for_final_spec_review": False,
            "ask_user_for_blockers_only": True,
            "verification_required": True,
        },
        "prompt": prompt,
    }
```

- [ ] **Step 3: Wire actions in main**

In `main()`, before `elif action == "list":`, add:

```python
    elif action in {"transformer", "transform", "auto"}:
        ok({"workflow": transformer_workflow(str(data.get("args") or data.get("objective") or data.get("requirement") or ""))})
```

- [ ] **Step 4: Verify plugin payload**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste
printf '{"action":"transformer","args":"build pairing recovery"}' | python3 tools/AutoByTaste.py
```

Expected: JSON with `ok: true`, `workflow.type: AutoByTaste_transformer`, `workflow.mode: transformer`, `workflow.policy.use_gsd: false`, and prompt text mentioning no GSD.

- [ ] **Step 5: Commit plugin action**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/plugins/AutoByTaste/tools/AutoByTaste.py
git commit -m "feat: add AutoByTaste transformer plugin action"
```

---

### Task 4: Slash command parser and runtime activation

**Files:**
- Modify: `go/internal/commands/slash_commands.go`
- Test: `go/internal/commands/slash_commands_test.go`

- [ ] **Step 1: Add parser tests**

Append to `go/internal/commands/slash_commands_test.go`:

```go
func TestAutoByTastePayloadFromTextTransformer(t *testing.T) {
	payload, err := AutoByTastePayloadFromText(`transformer "build pairing recovery"`)
	if err != nil {
		t.Fatalf("AutoByTastePayloadFromText: %v", err)
	}
	if !strings.Contains(payload, `"action":"transformer"`) {
		t.Fatalf("payload missing action: %s", payload)
	}
	if !strings.Contains(payload, `"args":"build pairing recovery"`) {
		t.Fatalf("payload missing args: %s", payload)
	}
}

func TestAutoByTasteTransformerAliases(t *testing.T) {
	for _, action := range []string{"transform", "auto"} {
		payload, err := AutoByTastePayloadFromText(action + ` "build pairing recovery"`)
		if err != nil {
			t.Fatalf("%s payload: %v", action, err)
		}
		if !strings.Contains(payload, `"action":"`+action+`"`) {
			t.Fatalf("payload missing action %s: %s", action, payload)
		}
	}
}
```

If `strings` is not already imported in the test file, add it to the import block.

- [ ] **Step 2: Run parser tests to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/commands -run 'TestAutoByTastePayloadFromTextTransformer|TestAutoByTasteTransformerAliases' -count=1
```

Expected: FAIL because transformer currently falls into default `run` action.

- [ ] **Step 3: Implement parser support**

In `AutoByTastePayloadFromText`, add a switch case before `case "run", "use", "skill":`:

```go
	case "transformer", "transform", "auto":
		payload := map[string]interface{}{"action": action}
		applyGSDArgs(payload, fields[1:], "args")
		return marshalPluginPayload(payload)
```

- [ ] **Step 4: Add helper functions for activation**

In `go/internal/commands/slash_commands.go`, below `AutoByTasteRunActivatesBrainstorming`, add:

```go
func AutoByTasteRunActivatesTransformer(args string) (string, bool) {
	fields, err := shellFields(strings.TrimSpace(args))
	if err != nil || len(fields) == 0 {
		return "", false
	}
	action := strings.ToLower(fields[0])
	if action != "transformer" && action != "transform" && action != "auto" {
		return "", false
	}
	if len(fields) == 1 {
		return "", true
	}
	return strings.TrimSpace(strings.Join(fields[1:], " ")), true
}
```

- [ ] **Step 5: Activate Transformer state from handler**

In `handleAutoByTaste`, replace the existing brainstorming activation block:

```go
	if AutoByTasteRunActivatesBrainstorming(args) && ctx != nil && ctx.ActiveRuntime != nil {
		if rt := ctx.ActiveRuntime(); rt != nil {
			rt.SetAutoByTastetate(runtime.NewBundledBrainstormingAutoByTastetate())
		}
	}
```

with:

```go
	if ctx != nil && ctx.ActiveRuntime != nil {
		if requirement, ok := AutoByTasteRunActivatesTransformer(args); ok {
			if rt := ctx.ActiveRuntime(); rt != nil {
				rt.SetAutoByTastetate(runtime.NewTransformerAutoByTastetate(requirement))
			}
		} else if AutoByTasteRunActivatesBrainstorming(args) {
			if rt := ctx.ActiveRuntime(); rt != nil {
				rt.SetAutoByTastetate(runtime.NewBundledBrainstormingAutoByTastetate())
			}
		}
	}
```

- [ ] **Step 6: Update help text**

In `handleAutoByTaste` help output, add examples:

```text
  /AutoByTaste transformer "Build a pairing recovery screen"
  /AutoByTaste auto "Fix flaky login test"
```

Also add this sentence before aliases:

```text
Transformer mode is AutoByTaste-native and does not use GSD.
```

- [ ] **Step 7: Update status rendering**

In `renderAutoByTastetatus`, after writing the first line, add:

```go
	if status.Mode != "" {
		sb.WriteString(fmt.Sprintf("\n  Mode: %s", status.Mode))
	}
	if status.WorkflowStage != "" {
		sb.WriteString(fmt.Sprintf("\n  Stage: %s", status.WorkflowStage))
	}
	if status.Requirement != "" {
		sb.WriteString(fmt.Sprintf("\n  Requirement: %s", status.Requirement))
	}
```

- [ ] **Step 8: Run command tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/commands -count=1
```

Expected: PASS.

- [ ] **Step 9: Commit slash command changes**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/commands/slash_commands.go go/internal/commands/slash_commands_test.go
git commit -m "feat: wire AutoByTaste transformer slash command"
```

---

### Task 5: Gateway project AutoByTaste Transformer state

**Files:**
- Modify: `go/internal/gateway/types.go`
- Modify: `go/internal/gateway/AutoByTaste_service.go`
- Test: `go/internal/gateway/AutoByTaste_service_test.go`
- Test: `go/internal/gateway/server_AutoByTaste_test.go`

- [ ] **Step 1: Add failing service test for Transformer auto-clear**

Append to `go/internal/gateway/AutoByTaste_service_test.go`:

```go
func TestAutoByTasteerviceTransformerAutoClearsUserReview(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	projectID := ProjectID("proj-transformer")
	service := NewAutoByTasteervice(repo, NewBundledAutoByTasteCatalog(), nil, func() time.Time {
		return time.Unix(1700000000, 0).UTC()
	})

	state, err := service.StartProjectWorkflow(ctx, projectID, "transformer", "build pairing recovery")
	if err != nil {
		t.Fatalf("StartProjectWorkflow: %v", err)
	}
	if state.Mode != "transformer" {
		t.Fatalf("mode = %q", state.Mode)
	}
	if state.Requirement != "build pairing recovery" {
		t.Fatalf("requirement = %q", state.Requirement)
	}

	for _, req := range []AutoByTasteMilestoneRequest{
		{Milestone: "context_explored"},
		{Milestone: "visual_companion_decided"},
		{Milestone: "clarifying_questions_complete"},
		{Milestone: "approaches_proposed"},
		{Milestone: "design_approved"},
		{Milestone: "spec_written", SpecPath: "docs/AutoByTaste/specs/2026-05-09-demo-design.md"},
		{Milestone: "spec_committed", SpecCommit: "abc1234"},
		{Milestone: "spec_self_reviewed", Note: "self-review passed"},
	} {
		state, err = service.RequestMilestone(ctx, projectID, req)
		if err != nil {
			t.Fatalf("RequestMilestone(%s): %v", req.Milestone, err)
		}
	}

	if state.Status != AutoByTastetatusCleared {
		t.Fatalf("status = %q", state.Status)
	}
	if state.Blocked {
		t.Fatalf("transformer state should be unblocked")
	}
	if !state.Milestones["user_review_approved"] || !state.Milestones["writing_plans_ready"] {
		t.Fatalf("auto-clear milestones missing: %#v", state.Milestones)
	}
	if state.WorkflowStage != "planning" {
		t.Fatalf("workflow stage = %q", state.WorkflowStage)
	}
}
```

Ensure the test file imports `context`, `testing`, and `time`.

- [ ] **Step 2: Run service test to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -run TestAutoByTasteerviceTransformerAutoClearsUserReview -count=1
```

Expected: FAIL because gateway state lacks Transformer fields and `transformer` workflow start is unsupported.

- [ ] **Step 3: Add gateway state fields**

In `go/internal/gateway/types.go`, add fields to `AutoByTasteProjectState` after `Skill`:

```go
	Mode              string   `json:"mode,omitempty"`
	Requirement       string   `json:"requirement,omitempty"`
	AutoClearSpecGate bool     `json:"auto_clear_spec_gate,omitempty"`
	WorkflowStage     string   `json:"workflow_stage,omitempty"`
	SelectedSkills    []string `json:"selected_skills,omitempty"`
```

- [ ] **Step 4: Add request mode fields**

In `go/internal/gateway/AutoByTaste_service.go`, update `AutoByTasteRunRequest`:

```go
type AutoByTasteRunRequest struct {
	Skill string `json:"skill"`
	Args  string `json:"args,omitempty"`
	Mode  string `json:"mode,omitempty"`
}
```

- [ ] **Step 5: Add Transformer workflow start logic**

At the top of `StartProjectWorkflow`, after trimming `skill`, normalize transformer aliases:

```go
	trimmedSkill := strings.TrimSpace(skill)
	mode := ""
	if trimmedSkill == "transformer" || trimmedSkill == "transform" || trimmedSkill == "auto" {
		mode = "transformer"
		trimmedSkill = "brainstorming"
	}
	workflow, ok := s.catalog.Workflow(trimmedSkill)
```

Replace subsequent uses of `strings.TrimSpace(skill)` in that function with `trimmedSkill`.

After constructing `state`, add:

```go
	if mode == "transformer" {
		state.Mode = "transformer"
		state.Requirement = strings.TrimSpace(args)
		state.AutoClearSpecGate = true
		state.WorkflowStage = "spec"
		state.SelectedSkills = []string{
			"using-AutoByTaste",
			"brainstorming",
			"writing-plans",
			"test-driven-development",
			"requesting-code-review",
			"receiving-code-review",
			"systematic-debugging",
			"verification-before-completion",
			"finishing-a-development-branch",
		}
	}
```

- [ ] **Step 6: Add gateway auto-clear logic**

In `recomputeAutoByTastetate`, before checking `user_review_approved`, add:

```go
	if state.Mode == "transformer" && state.AutoClearSpecGate && state.Milestones["spec_written"] && state.Milestones["spec_committed"] && state.Milestones["spec_self_reviewed"] {
		state.Milestones["user_review_approved"] = true
		state.Milestones["writing_plans_ready"] = true
		state.Status = AutoByTastetatusCleared
		state.Blocked = false
		state.NextRequired = "writing_plans_ready"
		state.WorkflowStage = "planning"
		return
	}
```

- [ ] **Step 7: Preserve selected skills in clone helpers if present**

Search for `cloneAutoByTastetate` in gateway files. If it copies maps only, add:

```go
	if in.SelectedSkills != nil {
		out.SelectedSkills = append([]string(nil), in.SelectedSkills...)
	}
```

Run:

```bash
rg -n "func cloneAutoByTastetate|SelectedSkills" /Users/dev/autobytaste/taste-code/go/internal/gateway
```

Expected: clone function includes selected skills copy.

- [ ] **Step 8: Update HTTP start handler if needed**

Search:

```bash
rg -n "StartProjectWorkflow|AutoByTasteRunRequest" /Users/dev/autobytaste/taste-code/go/internal/gateway/server.go
```

If the handler passes `req.Skill` and `req.Args`, no extra change is needed because `skill: transformer` now works. If it ignores `mode`, keep it that way for this first implementation.

- [ ] **Step 9: Add HTTP start test for Transformer**

Append to `go/internal/gateway/server_AutoByTaste_test.go`:

```go
func TestServerAutoByTastetartTransformer(t *testing.T) {
	server, credential, project := newAutoByTasteerverFixture(t)
	startReq := httptest.NewRequest(http.MethodPost, "/api/gateway/projects/"+string(project.ID)+"/AutoByTaste/start", bytes.NewBufferString(`{"skill":"transformer","args":"build pairing recovery"}`))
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
	if state.Skill != "brainstorming" {
		t.Fatalf("skill = %q", state.Skill)
	}
	if state.Mode != "transformer" {
		t.Fatalf("mode = %q", state.Mode)
	}
	if state.Requirement != "build pairing recovery" {
		t.Fatalf("requirement = %q", state.Requirement)
	}
	if !state.AutoClearSpecGate || state.WorkflowStage != "spec" {
		t.Fatalf("unexpected transformer metadata: %#v", state)
	}
}
```

- [ ] **Step 10: Run gateway tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/gateway -count=1
```

Expected: PASS.

- [ ] **Step 11: Commit gateway changes**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/gateway/types.go go/internal/gateway/AutoByTaste_service.go go/internal/gateway/AutoByTaste_service_test.go go/internal/gateway/server_AutoByTaste_test.go
git commit -m "feat: add transformer mode to project AutoByTaste state"
```

---

### Task 6: Flutter runtime model parsing

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add failing ProjectAutoByTastetate parsing test**

Append to `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('ProjectAutoByTastetate parses transformer metadata', () {
  final state = ProjectAutoByTastetate.fromJson({
    'project_id': 'proj-1',
    'active': true,
    'skill': 'brainstorming',
    'mode': 'transformer',
    'requirement': 'build pairing recovery',
    'auto_clear_spec_gate': true,
    'workflow_stage': 'planning',
    'selected_skills': ['brainstorming', 'writing-plans'],
    'status': 'cleared',
    'blocked': false,
    'next_required': 'writing_plans_ready',
    'milestones': {'writing_plans_ready': true},
  });

  expect(state.mode, 'transformer');
  expect(state.requirement, 'build pairing recovery');
  expect(state.autoClearSpecGate, isTrue);
  expect(state.workflowStage, 'planning');
  expect(state.selectedSkills, ['brainstorming', 'writing-plans']);
  expect(state.isTransformer, isTrue);
});
```

- [ ] **Step 2: Add failing RuntimeAutoByTastetatus parsing test**

Append to the same file:

```dart
test('RuntimeAutoByTastetatus parses transformer metadata', () {
  final status = RuntimeAutoByTastetatus.fromJson({
    'active': true,
    'skill': 'brainstorming',
    'mode': 'transformer',
    'requirement': 'build pairing recovery',
    'auto_clear_spec_gate': true,
    'workflow_stage': 'planning',
    'gate': 'brainstorming_hard_gate',
    'status': 'cleared',
    'next_required': 'writing_plans_ready',
    'blocked': false,
    'message': 'Transformer mode auto-cleared the spec gate; writing-plans is allowed.',
  });

  expect(status.mode, 'transformer');
  expect(status.requirement, 'build pairing recovery');
  expect(status.autoClearSpecGate, isTrue);
  expect(status.workflowStage, 'planning');
  expect(status.label, 'brainstorming · transformer · cleared');
});
```

- [ ] **Step 3: Run tests to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name transformer
```

Expected: FAIL because the new fields/getters do not exist.

- [ ] **Step 4: Add ProjectAutoByTastetate fields**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, update `ProjectAutoByTastetate` constructor with optional fields after `skill`:

```dart
    this.mode = '',
    this.requirement = '',
    this.autoClearSpecGate = false,
    this.workflowStage = '',
    this.selectedSkills = const [],
```

Update `ProjectAutoByTastetate.inactive()` with:

```dart
        mode = '',
        requirement = '',
        autoClearSpecGate = false,
        workflowStage = '',
        selectedSkills = const [],
```

Update `fromJson` with:

```dart
      mode: _string(data['mode']),
      requirement: _string(data['requirement']),
      autoClearSpecGate: data['auto_clear_spec_gate'] == true,
      workflowStage: _string(data['workflow_stage']),
      selectedSkills: _list(data['selected_skills']).map(_string).toList(),
```

Add final fields after `skill`:

```dart
  final String mode;
  final String requirement;
  final bool autoClearSpecGate;
  final String workflowStage;
  final List<String> selectedSkills;
```

Add getter:

```dart
  bool get isTransformer => mode == 'transformer';
```

Update `copyWith` signature and returned constructor with matching fields:

```dart
    String? mode,
    String? requirement,
    bool? autoClearSpecGate,
    String? workflowStage,
    List<String>? selectedSkills,
```

and

```dart
      mode: mode ?? this.mode,
      requirement: requirement ?? this.requirement,
      autoClearSpecGate: autoClearSpecGate ?? this.autoClearSpecGate,
      workflowStage: workflowStage ?? this.workflowStage,
      selectedSkills: selectedSkills ?? this.selectedSkills,
```

- [ ] **Step 5: Add RuntimeAutoByTastetatus fields**

In `RuntimeAutoByTastetatus`, update constructor with required fields after `skill`:

```dart
    required this.mode,
    required this.requirement,
    required this.autoClearSpecGate,
    required this.workflowStage,
```

Update inactive constructor:

```dart
        mode = '',
        requirement = '',
        autoClearSpecGate = false,
        workflowStage = '',
```

Update `fromJson`:

```dart
      mode: _string(json['mode']),
      requirement: _string(json['requirement']),
      autoClearSpecGate: json['auto_clear_spec_gate'] == true,
      workflowStage: _string(json['workflow_stage']),
```

Add final fields:

```dart
  final String mode;
  final String requirement;
  final bool autoClearSpecGate;
  final String workflowStage;
```

Update `label` getter:

```dart
    final name = skill.trim().isEmpty ? 'AutoByTaste' : skill.trim();
    if (mode == 'transformer') {
      return '$name · transformer · $stateLabel';
    }
    return '$name · $stateLabel';
```

- [ ] **Step 6: Run Flutter model tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name transformer
```

Expected: PASS.

- [ ] **Step 7: Commit Flutter model parsing**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: parse transformer AutoByTaste metadata in ui"
```

---

### Task 7: Flutter AutoByTaste panel rendering

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart`
- Test: `clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart`

- [ ] **Step 1: Add failing widget test**

Append to `clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart`:

```dart
testWidgets('AutoByTaste panel renders transformer mode and stage',
    (tester) async {
  final state = ProjectAutoByTastetate.fromJson({
    'project_id': 'proj-1',
    'active': true,
    'skill': 'brainstorming',
    'mode': 'transformer',
    'requirement': 'build pairing recovery',
    'auto_clear_spec_gate': true,
    'workflow_stage': 'planning',
    'status': 'cleared',
    'blocked': false,
    'next_required': 'writing_plans_ready',
    'milestones': {
      'spec_written': true,
      'spec_committed': true,
      'spec_self_reviewed': true,
      'user_review_approved': true,
      'writing_plans_ready': true,
    },
    'message':
        'Transformer mode auto-cleared the spec gate; writing-plans is allowed.',
  });

  await tester.pumpWidget(MaterialApp(
    home: Scaffold(
      body: AutoByTastePanel(
        state: state,
        connected: true,
        busy: false,
        onStart: () async {},
        onRequestMilestone: (_) async {},
        onApprove: () async {},
        onRefresh: () async {},
      ),
    ),
  ));

  expect(find.text('Mode: transformer'), findsOneWidget);
  expect(find.text('Stage: planning'), findsOneWidget);
  expect(find.text('Requirement: build pairing recovery'), findsOneWidget);
  expect(find.text('Transformer auto-clears final spec review'), findsOneWidget);
});
```

- [ ] **Step 2: Run widget test to verify failure**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/AutoByTaste_panel_test.dart --plain-name transformer
```

Expected: FAIL because the panel does not render Transformer fields.

- [ ] **Step 3: Render Transformer metadata in status card**

In `AutoByTastePanel._statusCard()`, after the skill `Text`, add:

```dart
          if (state.isTransformer) ...[
            const SizedBox(height: 6),
            const Text(
              'Mode: transformer',
              style: TextStyle(color: _blue, fontSize: 12),
            ),
          ],
          if (state.workflowStage.isNotEmpty) ...[
            const SizedBox(height: 6),
            Text(
              'Stage: ${state.workflowStage}',
              style: const TextStyle(color: _muted, fontSize: 12),
            ),
          ],
          if (state.requirement.isNotEmpty) ...[
            const SizedBox(height: 6),
            Text(
              'Requirement: ${state.requirement}',
              style: const TextStyle(color: _muted, fontSize: 12),
            ),
          ],
```

- [ ] **Step 4: Render Transformer policy copy**

Still in `_statusCard()`, after the `Next:` block, add:

```dart
          if (state.isTransformer && state.autoClearSpecGate) ...[
            const SizedBox(height: 6),
            const Text(
              'Transformer auto-clears final spec review',
              style: TextStyle(color: _green, fontSize: 12),
            ),
          ],
```

- [ ] **Step 5: Adjust approval action for Transformer**

In `_activeActions()`, change:

```dart
    final canApprove = state.nextRequired == 'user_review_approved';
```

to:

```dart
    final canApprove =
        state.nextRequired == 'user_review_approved' && !state.isTransformer;
```

This prevents the UI from encouraging manual approval in Transformer mode.

- [ ] **Step 6: Run AutoByTaste panel tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/AutoByTaste_panel_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit panel rendering**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart clients/flutter/tastecode_ui/test/AutoByTaste_panel_test.dart
git commit -m "feat: show transformer mode in AutoByTaste panel"
```

---

### Task 8: Full verification and regression pass

**Files:**
- No code changes unless tests expose failures.

- [ ] **Step 1: Run Go unit tests for changed packages**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime ./internal/session ./internal/commands ./internal/gateway -count=1
```

Expected: PASS for all listed packages.

- [ ] **Step 2: Run Flutter focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/AutoByTaste_panel_test.dart test/AutoByTaste_state_lifecycle_test.dart test/right_panel_tabs_test.dart
```

Expected: PASS.

- [ ] **Step 3: Run plugin smoke tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste
printf '{"action":"transformer","args":"build pairing recovery"}' | python3 tools/AutoByTaste.py | python3 -m json.tool >/tmp/AutoByTaste-transformer.json
python3 - <<'PY'
import json
p=json.load(open('/tmp/AutoByTaste-transformer.json'))
assert p['ok'] is True
assert p['workflow']['type'] == 'AutoByTaste_transformer'
assert p['workflow']['mode'] == 'transformer'
assert p['workflow']['policy']['use_gsd'] is False
print('plugin smoke ok')
PY
```

Expected: prints `plugin smoke ok`.

- [ ] **Step 4: Inspect git diff**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff --stat
git diff -- go/internal/runtime/AutoByTaste_state.go go/internal/session/session.go go/plugins/AutoByTaste/tools/AutoByTaste.py go/internal/commands/slash_commands.go go/internal/gateway/types.go go/internal/gateway/AutoByTaste_service.go clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/lib/src/components/AutoByTaste_panel.dart
```

Expected: Diff only implements Transformer mode, does not add GSD calls, and does not alter normal brainstorming approval behavior.

- [ ] **Step 5: Final commit if any verification fixes were needed**

If Task 8 required fixes, commit them:

```bash
cd /Users/dev/autobytaste/taste-code
git add <fixed-files>
git commit -m "fix: stabilize transformer AutoByTaste mode"
```

If no fixes were needed, do not create an empty commit.

---

## Self-review against spec

- Spec requires AutoByTaste-native mode, no GSD: covered by plugin policy, slash command, and verification diff check.
- Spec requires `/AutoByTaste transformer`, `/AutoByTaste transform`, `/AutoByTaste auto`: covered by command parser tests and plugin actions.
- Spec requires auto-clear only after spec written/committed/self-reviewed: covered by runtime and gateway auto-clear tests.
- Spec requires normal brainstorming unchanged: covered by normal brainstorming regression test.
- Spec requires UI displays mode/stage: covered by Flutter model and panel tests.
- Spec requires final verification: covered by Task 8 verification commands.
- Placeholder scan: no `TBD`, `TODO`, or unspecified implementation steps are intentionally present.
