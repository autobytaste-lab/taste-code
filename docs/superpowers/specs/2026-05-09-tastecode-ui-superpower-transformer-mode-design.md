# TasteCode UI AutoByTaste Transformer Mode Design

## Summary

Transformer mode is a AutoByTaste-native autonomous workflow for `tastecode_ui`. It lets a user provide a requirement once, then guides the assistant through the bundled AutoByTaste skills from requirement intake to verified completion without requiring advisor/admin approval prompts or a final manual spec-review approval pause.

Transformer mode does not use GSD, roadmap phases, or `.planning/ROADMAP.md`. It lives in the AutoByTaste workflow layer and orchestrates existing AutoByTaste skills: brainstorming, writing-plans, test-driven-development, review, debugging, verification, and branch finishing.

## Goals

- Add a AutoByTaste-native mode named `transformer` for requirement-to-completion work.
- Support slash commands such as `/AutoByTaste transformer "build X"`, with aliases `/AutoByTaste transform` and `/AutoByTaste auto`.
- Preserve AutoByTaste discipline: context exploration, clarification when required, design/spec, implementation plan, TDD, code review, debugging, and verification.
- Automatically clear the final brainstorming spec-review gate after the spec is written, committed, and self-reviewed.
- Avoid advisor/admin approval prompts for normal coding progress.
- Ask the user only for clarification blockers, destructive actions, credentials, payments, deployment, or irreversible operations.
- Keep normal `/AutoByTaste bootstrap` and `/AutoByTaste run brainstorming` behavior unchanged.

## Non-goals

- Do not integrate this mode with GSD.
- Do not create or update `.planning/ROADMAP.md`.
- Do not bypass all brainstorming behavior.
- Do not remove verification; verification is automatic and required.
- Do not allow unsafe/destructive actions without user confirmation.

## User experience

A user starts Transformer mode from the UI or CLI:

```text
/AutoByTaste transformer "add a mobile pairing recovery screen"
```

The command starts a live AutoByTaste workflow and reports:

```text
Transformer mode started.

Requirement:
add a mobile pairing recovery screen

Workflow:
1. Spec with brainstorming
2. Auto-clear final spec-review gate after spec commit and self-review
3. Write implementation plan
4. Implement with TDD
5. Review code
6. Debug/fix failures
7. Verify before completion
8. Finish branch/report

Policy:
- GSD disabled
- No advisor/admin approval prompts
- Ask user only for clarification blockers or safety-critical actions
```

After the assistant writes, commits, and self-reviews the spec, the runtime automatically clears the final user-review gate and permits transition to `writing-plans`.

## Workflow

Transformer mode follows this sequence:

1. Receive user requirement.
2. Activate AutoByTaste state in `transformer` mode.
3. Use `using-AutoByTaste` and `brainstorming` to explore context and produce a focused design/spec.
4. Ask clarification questions only if the requirement cannot safely produce a spec.
5. Write the spec to `docs/AutoByTaste/specs/YYYY-MM-DD-<topic>-design.md`.
6. Commit the spec.
7. Self-review the spec for placeholders, contradictions, scope problems, and ambiguity.
8. Auto-clear the final user-review milestone.
9. Invoke `writing-plans` to create an implementation plan.
10. Execute the plan using `test-driven-development`.
11. Use `subagent-driven-development` only when the plan contains independent parallel chunks.
12. Run `requesting-code-review` after implementation.
13. If review feedback or tests expose problems, use `receiving-code-review` and `systematic-debugging`.
14. Run `verification-before-completion` before claiming success.
15. Use `finishing-a-development-branch` when branch cleanup, merge, or PR guidance is needed.

## Skills used

Transformer mode selects this skill chain by default:

```text
using-AutoByTaste
brainstorming
writing-plans
test-driven-development
requesting-code-review
receiving-code-review
systematic-debugging
verification-before-completion
finishing-a-development-branch
```

It may include `subagent-driven-development` when the implementation plan has independent tasks that can be worked in parallel.

## Runtime state design

Extend AutoByTaste runtime state with mode and workflow metadata.

```go
type AutoByTasteMode string

const (
    AutoByTasteModeSkill       AutoByTasteMode = "skill"
    AutoByTasteModeTransformer AutoByTasteMode = "transformer"
)

type AutoByTasteWorkflowStage string

const (
    AutoByTastetageSpec           AutoByTasteWorkflowStage = "spec"
    AutoByTastetagePlanning       AutoByTasteWorkflowStage = "planning"
    AutoByTastetageImplementation AutoByTasteWorkflowStage = "implementation"
    AutoByTastetageReview         AutoByTasteWorkflowStage = "review"
    AutoByTastetageDebugging      AutoByTasteWorkflowStage = "debugging"
    AutoByTastetageVerification   AutoByTasteWorkflowStage = "verification"
    AutoByTastetageFinished       AutoByTasteWorkflowStage = "finished"
)
```

Add fields to `AutoByTastetate`:

```go
Mode              AutoByTasteMode          `json:"mode,omitempty"`
Requirement       string                  `json:"requirement,omitempty"`
AutoClearSpecGate bool                    `json:"auto_clear_spec_gate,omitempty"`
WorkflowStage     AutoByTasteWorkflowStage `json:"workflow_stage,omitempty"`
SelectedSkills    []string                `json:"selected_skills,omitempty"`
```

Normal AutoByTaste skill usage should keep `Mode` empty or `skill`, and should keep `AutoClearSpecGate` false.

## State constructor

Add a constructor for Transformer mode:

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

## Gate behavior

Existing brainstorming behavior waits for `MilestoneUserReviewApproved`. Transformer mode changes only this final gate.

When all of these are true:

```text
Mode == transformer
AutoClearSpecGate == true
spec_written == true
spec_committed == true
spec_self_reviewed == true
```

then the runtime marks:

```text
user_review_approved = true
writing_plans_ready = true
```

and clears the gate:

```go
if s.Mode == AutoByTasteModeTransformer &&
   s.AutoClearSpecGate &&
   s.MilestoneComplete(MilestoneSpecWritten) &&
   s.MilestoneComplete(MilestoneSpecCommitted) &&
   s.MilestoneComplete(MilestoneSpecSelfReviewed) {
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

This preserves the normal manual approval behavior for non-Transformer AutoByTaste sessions.

## Plugin command design

Extend `go/plugins/AutoByTaste/tools/AutoByTaste.py` with actions:

```text
transformer
transform
auto
```

The action returns a structured workflow payload, for example:

```json
{
  "ok": true,
  "workflow": {
    "type": "AutoByTaste_transformer",
    "requirement": "build X",
    "mode": "transformer",
    "auto_clear_spec_gate": true,
    "skills": [
      "using-AutoByTaste",
      "brainstorming",
      "writing-plans",
      "test-driven-development",
      "requesting-code-review",
      "receiving-code-review",
      "systematic-debugging",
      "verification-before-completion",
      "finishing-a-development-branch"
    ],
    "policy": {
      "use_gsd": false,
      "ask_user_for_final_spec_review": false,
      "ask_user_for_blockers_only": true,
      "verification_required": true
    }
  }
}
```

The payload should include a prompt instructing the assistant to follow the workflow and to avoid GSD.

## Slash command design

Extend `/AutoByTaste` parsing so these commands activate Transformer mode:

```text
/AutoByTaste transformer "requirement"
/AutoByTaste transform "requirement"
/AutoByTaste auto "requirement"
```

The slash command handler should:

1. Parse the subcommand and requirement.
2. Call the AutoByTaste plugin action to build the workflow payload.
3. Activate runtime state using `NewTransformerAutoByTastetate(requirement)`.
4. Persist session state.
5. Return the workflow prompt to the assistant/user.

Normal `/AutoByTaste bootstrap`, `/AutoByTaste run`, `/AutoByTaste load`, and `/AutoByTaste list` behavior remains unchanged.

## tastecode_ui integration

`tastecode_ui` should display Transformer mode in the same AutoByTaste status surfaces that currently show live AutoByTaste gate state.

The UI should distinguish:

```text
AutoByTaste: brainstorming
Mode: transformer
Stage: spec/planning/implementation/review/debugging/verification/finished
Policy: auto-clears final spec review
```

When the mode auto-clears the gate, UI copy should avoid implying that the user manually approved anything. It should say:

```text
Transformer auto-cleared final spec review after spec commit and self-review.
```

If the user starts normal brainstorming mode, existing manual review language remains unchanged.

## Error handling

Transformer mode should stop and ask the user when:

- The requirement is too ambiguous to write a safe spec.
- A destructive or irreversible action is needed.
- Credentials, payment, deployment, or external account access is required.
- Verification cannot be run because dependencies or environment access are missing.

Transformer mode should not stop for:

- final spec-review approval after self-review passes
- routine implementation steps
- routine test execution
- automatic code review
- debugging after test failures

## Testing strategy

Add runtime unit tests for:

1. Normal brainstorming still waits for user approval after spec commit and self-review.
2. Transformer mode auto-clears after spec written, committed, and self-reviewed.
3. Transformer mode sets `WorkflowStage` to `planning` after auto-clear.
4. Transformer mode persists and restores through session state.
5. `/AutoByTaste transformer` activates Transformer runtime state.
6. `/AutoByTaste auto` and `/AutoByTaste transform` aliases behave the same.
7. UI status rendering shows Transformer mode and stage when present.

Add plugin tests or command tests for:

- `AutoByTaste.py` returns a `AutoByTaste_transformer` workflow payload.
- Missing requirement returns a helpful error or prompt.
- The payload explicitly sets `use_gsd` to false.

## Rollout plan

1. Add state fields, constants, constructor, and auto-clear logic.
2. Add tests for state transitions.
3. Add AutoByTaste plugin workflow action.
4. Wire slash command activation.
5. Update `tastecode_ui` to render Transformer mode/stage.
6. Add command/UI regression tests.
7. Document user-facing examples.

## Acceptance criteria

- `/AutoByTaste transformer "build X"` starts Transformer mode.
- Transformer mode does not call or require GSD.
- Transformer mode auto-clears the final spec-review gate only after spec write, commit, and self-review are complete.
- Normal AutoByTaste brainstorming still requires manual user approval.
- The assistant continues from spec to planning automatically in Transformer mode.
- Final verification remains required before completion claims.
- `tastecode_ui` clearly displays Transformer mode and current workflow stage.
