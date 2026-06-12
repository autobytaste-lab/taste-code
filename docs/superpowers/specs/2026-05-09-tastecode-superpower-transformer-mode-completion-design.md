# TasteCode AutoByTaste Transformer Mode Completion Design

## Summary

This spec defines the remaining completion work for TasteCode AutoByTaste Transformer mode. It builds on the existing Transformer mode design and current in-progress implementation rather than replacing them.

Transformer mode is complete when a user can start a requirement-to-verified-completion workflow from either CLI/TUI or Flutter `tastecode_ui`, observe the same AutoByTaste state semantics in both places, and move automatically from committed/self-reviewed spec to implementation planning without a final manual spec-review approval prompt. It must keep normal brainstorming behavior unchanged and must not use GSD, `.planning/ROADMAP.md`, `/automation`, or autonomous roadmap flows.

## Baseline

The baseline includes the existing design and current unstaged implementation work in this branch. The completion spec assumes these concepts are preserved:

- AutoByTaste runtime fields for `mode`, `requirement`, `auto_clear_spec_gate`, `workflow_stage`, and `selected_skills`.
- A Transformer runtime constructor that starts from bundled brainstorming state.
- Auto-clear behavior for the final brainstorming spec-review gate after spec write, commit, and self-review.
- AutoByTaste plugin actions named `transformer`, `transform`, and `auto`.
- Gateway support for starting Transformer workflows and recomputing milestone state.
- Flutter model parsing for the new AutoByTaste status fields.
- Current CLI/web UI/server-launch work in the active working tree.

This spec does not redesign GSD, roadmap automation, or bundled AutoByTaste skill content. It defines the gap-closure behavior needed to make the existing Transformer mode implementation product-complete.

## Goals

- Complete Transformer mode end-to-end for both CLI/TUI and Flutter `tastecode_ui`.
- Use one shared AutoByTaste state contract across runtime, gateway, session persistence, and UI.
- Preserve normal `/AutoByTaste run brainstorming` manual review behavior.
- Preserve Transformer mode policy: no GSD, no roadmap automation, no advisor/admin approval prompts for routine coding progress.
- Auto-clear only the final brainstorming spec-review gate, and only after required evidence exists.
- Keep verification before completion mandatory.
- Provide enough tests to prevent regressions at runtime, plugin, CLI/TUI, gateway, and Flutter boundaries.

## Non-goals

- Do not replace the existing Transformer mode design.
- Do not add GSD, `.planning/ROADMAP.md`, `/automation`, or `/autonomous` integration.
- Do not bypass context exploration, spec writing, planning, TDD, review, debugging, or verification.
- Do not auto-approve destructive actions, credential usage, payments, deployments, or irreversible operations.
- Do not introduce a separate Flutter-only Transformer state store.

## User experience

### CLI/TUI

The primary command is:

```text
/AutoByTaste transformer "build X"
```

Aliases are:

```text
/AutoByTaste transform "build X"
/AutoByTaste auto "build X"
```

Starting the command activates bundled AutoByTaste brainstorming in Transformer mode, stores the requirement, and returns a workflow message that explains:

- Transformer mode is active.
- The captured requirement.
- GSD and roadmap automation are disabled.
- The final spec-review gate auto-clears after spec write, commit, and self-review.
- The assistant should ask only for clarification blockers or safety-critical operations.
- Verification before completion is required.

### Flutter `tastecode_ui`

The Flutter app must expose equivalent behavior. A user should be able to start or submit a Transformer requirement from the app and then observe live status in existing conversation/status surfaces.

The UI should show:

- Mode: `transformer`.
- Current workflow stage, such as `spec` or `planning`.
- Requirement text when available.
- Auto-clear policy when enabled.
- Selected AutoByTaste skill chain when available.
- Copy that distinguishes automatic spec-gate clearing from manual user approval.

Flutter must submit to and render from runtime/gateway state. It must not implement an independent Transformer workflow.

## Architecture

Transformer mode is a thin orchestration layer over existing AutoByTaste infrastructure.

### AutoByTaste plugin action

`go/plugins/AutoByTaste/tools/AutoByTaste.py` owns the structured workflow payload for `transformer`, `transform`, and `auto` actions. The payload must include:

- `type: AutoByTaste_transformer`
- `mode: transformer`
- normalized `requirement`
- `auto_clear_spec_gate: true`
- ordered AutoByTaste skill chain
- policy fields with `use_gsd: false`, `ask_user_for_final_spec_review: false`, `ask_user_for_blockers_only: true`, and `verification_required: true`
- a prompt telling the assistant to follow the Transformer workflow and avoid GSD

### CLI/TUI slash command handling

The `/AutoByTaste` command handler must recognize `transformer`, `transform`, and `auto` subcommands. It should:

1. Extract the requirement.
2. Build or retrieve the Transformer workflow payload.
3. Activate `NewTransformerAutoByTastetate(requirement)`.
4. Persist session state.
5. Return user-visible workflow copy and the assistant prompt.

Aliases must behave identically except for the command text the user typed.

### Runtime AutoByTaste state

Runtime state remains the local source of truth for CLI/TUI gate enforcement. It stores Transformer metadata and blocks implementation tools while the brainstorming gate is incomplete.

Transformer mode auto-clears only when all conditions are true:

```text
mode == transformer
auto_clear_spec_gate == true
spec_written == true
spec_committed == true
spec_self_reviewed == true
```

Auto-clear marks:

```text
user_review_approved = true
writing_plans_ready = true
status = cleared
blocked = false
next_required = writing_plans_ready
workflow_stage = planning
```

Normal bundled brainstorming must remain blocked after spec commit/self-review until explicit user approval.

### Gateway/project state

Gateway project state supports app-facing start, status, subscription, and milestone APIs. It should normalize Transformer aliases to `mode = transformer` and `skill = brainstorming`, store the same Transformer metadata, and apply the same auto-clear conditions as runtime state.

The gateway state contract should be considered the canonical app-facing schema for Flutter rendering.

### Flutter UI

Flutter parses and renders the shared state fields. Existing conversation, sidebar, and server-control patterns should be reused. Transformer UI additions should be status presentation and start/submit affordances, not a separate workflow engine.

## Data flow

### CLI/TUI start path

1. User enters `/AutoByTaste transformer "build X"`.
2. Slash command parser identifies Transformer mode and extracts `build X`.
3. Runtime creates Transformer AutoByTaste state from the requirement.
4. Session persistence stores the new fields.
5. User and assistant receive the workflow prompt/status message.
6. The AutoByTaste gate blocks implementation until spec milestones are complete.

### Flutter/gateway start path

1. User submits a Transformer requirement from `tastecode_ui`.
2. UI sends a AutoByTaste start request with `mode: transformer` or a supported alias.
3. Gateway normalizes aliases to Transformer brainstorming.
4. Gateway stores project state with Transformer metadata.
5. UI renders the returned state and updates it from refresh/subscription events.

### Milestone path

For runtime and gateway state, completing `spec_written`, `spec_committed`, and `spec_self_reviewed` triggers Transformer auto-clear. The next stage becomes `planning`. Normal brainstorming does not auto-clear.

## Error handling and safety

Transformer mode stops and asks the user when:

- The requirement is too ambiguous to write a safe, focused spec.
- A destructive or irreversible operation is required.
- Credentials, payments, deployment, external account access, or production data access is required.
- Verification cannot run because required local dependencies or environment access are missing.
- The user changes scope after the spec or plan is underway.

Transformer mode does not stop for:

- Final spec-review approval after spec write, commit, and self-review evidence exists.
- Routine implementation steps.
- Routine test execution.
- Code review requests.
- Debugging after test or review failures.
- Local non-destructive file reads and searches needed for context.

If auto-clear evidence is incomplete, the runtime or gateway should report the missing milestone instead of proceeding. If UI state is stale, the UI should refresh and render the latest runtime/gateway state rather than claiming the gate is cleared.

## Testing strategy

### Runtime tests

- Constructor sets Transformer mode, requirement, workflow stage, selected skills, and auto-clear policy.
- Transformer auto-clears only after spec write, commit, and self-review.
- Normal brainstorming still requires explicit user review.
- Session persistence round-trips all Transformer fields.
- Gate enforcement still blocks implementation tools before auto-clear.

### Plugin tests

- `transformer`, `transform`, and `auto` actions return a `AutoByTaste_transformer` workflow.
- Payload disables GSD and requires verification.
- Missing requirement behavior is helpful and does not produce an unsafe implementation prompt.

### CLI/TUI tests

- `/AutoByTaste transformer "build X"` activates Transformer runtime state.
- `/AutoByTaste transform "build X"` and `/AutoByTaste auto "build X"` behave as aliases.
- Returned copy communicates the workflow and policy.
- The command persists state into the active session.

### Gateway/API tests

- Start request with `mode: transformer` creates Transformer project state.
- Alias skill/action names normalize to Transformer mode.
- Milestone requests trigger auto-clear only at the correct point.
- Normal brainstorming remains unchanged.

### Flutter tests

- Models parse `mode`, `requirement`, `auto_clear_spec_gate`, `workflow_stage`, and `selected_skills`.
- Status and conversation surfaces show Transformer mode/stage/policy copy.
- UI does not claim manual approval when Transformer auto-clear happened.
- UI can submit or initiate a Transformer requirement through the app-facing runtime/gateway path.

## Acceptance criteria

Transformer mode is complete when all of these are true:

1. CLI/TUI users can start Transformer mode with `/AutoByTaste transformer`, `/AutoByTaste transform`, and `/AutoByTaste auto`.
2. Flutter users can start or submit an equivalent Transformer requirement and observe the same state semantics.
3. Runtime, gateway, session persistence, and Flutter models share the same Transformer fields.
4. Transformer mode auto-clears the final spec-review gate only after spec write, commit, and self-review.
5. Normal brainstorming still requires manual user review.
6. GSD and roadmap automation remain disabled for Transformer workflows.
7. The UI clearly distinguishes automatic spec-gate clearing from manual approval.
8. Verification before completion remains required.
9. Tests cover runtime, plugin, CLI/TUI, gateway, and Flutter boundaries.

## Implementation boundary

This spec is suitable for one implementation plan. The plan should focus on auditing current unstaged work against the acceptance criteria, filling missing tests and behavior, and avoiding unrelated refactors. If implementation discovers unrelated launcher or UI cleanup work, it should be separated unless it directly affects Transformer mode start/status behavior.
