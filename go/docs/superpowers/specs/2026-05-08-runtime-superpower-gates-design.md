# Runtime AutoByTaste Gates Design

## Summary

TasteCode should treat bundled AutoByTaste workflows as first-class runtime state when they are active, beginning with the `brainstorming` skill. The AutoByTaste plugin remains responsible for reading bundled skill files and composing skill prompts, but the Go runtime becomes the source of truth for active workflow state, hard-gate enforcement, milestones, and frontend status.

Version 1 is intentionally scoped to bundled AutoByTaste only. It improves bundled skill discovery/loading, enforces the `brainstorming` hard gate, tracks workflow milestones, persists gate state with sessions, and exposes active status in the TUI, Web API, and Flutter UI. It does not add user-local custom skills, generic plugin-declared gates, or a broad workflow engine.

## Goals

- Make bundled AutoByTaste skill discovery and loading reliable and explicit.
- Activate runtime-owned workflow state when `/AutoByTaste run brainstorming` is used.
- Enforce the `brainstorming` hard gate before implementation behavior begins.
- Track required brainstorming milestones using explicit markers and obvious inference.
- Persist active AutoByTaste state across session resume.
- Show active AutoByTaste gate status in TUI, Web API, and Flutter UI.
- Produce clear errors for missing plugin assets, missing skill files, and gate conflicts.

## Non-goals

- User-local or configured custom skill directories.
- Skill override/merge behavior.
- General workflow-gate declarations for arbitrary plugins.
- Complex milestone editing UI.
- Automatic implementation planning before the user approves the written spec.

## Existing context

The current `/AutoByTaste` command is registered in `internal/commands/slash_commands.go` and delegates to the bundled `AutoByTaste` plugin tool. The plugin's native Go direct tool and mcp-go stdio server list, search, load, and compose prompts from `plugins/AutoByTaste/assets/skills`. Current behavior is mostly prompt composition: the runtime does not own active AutoByTaste state, does not persist gates, and does not expose a structured active workflow object to all frontends.

## Architecture

Add a small runtime/session model for active bundled AutoByTaste workflows. The model can be named `AutoByTastetate` or equivalent and should be attached to the active conversation/session state.

The state should include:

- `active`: whether a AutoByTaste workflow is active.
- `skill`: active skill name, for example `brainstorming`.
- `source_type`: `bundled` for v1.
- `source_path`: stable relative path such as `plugins/AutoByTaste/assets/skills/brainstorming/SKILL.md`.
- `gate`: gate identifier such as `brainstorming_hard_gate`.
- `status`: one of `inactive`, `active`, `awaiting_user_review`, or `cleared`.
- `blocked`: whether implementation behavior is currently blocked.
- `milestones`: map or list of required milestone states.
- `next_required`: short machine-readable next step.
- `spec_path`: written design spec path when known.
- `spec_commit`: commit hash that includes the spec when known.
- `message`: concise human-readable status.
- timestamps for activation and last update.

`/AutoByTaste run <skill>` should still invoke the plugin. For recognized bundled gated skills, initially only `brainstorming`, the command/runtime activates `AutoByTastetate` after successful plugin output. The state is persisted with the session so status survives TUI, Web, Flutter, and resume flows.

Only one gated AutoByTaste workflow may be active at a time. If a second gated skill is requested while one is active, the runtime reports the current active gate and the remaining next step.

## Bundled skill discovery and loading

The plugin remains responsible for enumerating and reading bundled skill files. Its list/load/run output should include enough metadata for the command layer and frontends:

- skill name
- description
- source type: `bundled`
- stable relative source path
- whether the skill is recognized as runtime-gated
- gate identifier for gated skills
- composed prompt for `run`

The command layer should validate that the bundled AutoByTaste plugin and skill assets are available before reporting success. Clear errors should cover:

- missing bundled plugin directory
- missing tool script
- missing `assets/skills` directory
- requested skill not found
- invalid plugin JSON output

The `/AutoByTaste` help and guide text should surface the canonical v1 flow:

- `/AutoByTaste guide`
- `/AutoByTaste list`
- `/AutoByTaste search <query>`
- `/AutoByTaste load <skill>`
- `/AutoByTaste run brainstorming`
- `/AutoByTaste status`

Custom skill paths and override directories are deferred.

## Hard-gate enforcement

Hard-gate enforcement applies only to recognized bundled gated skills in v1, initially `brainstorming`.

When the `brainstorming` gate is active, the runtime should prevent assistant behavior that moves into implementation before the required workflow is complete. Enforcement has layered checks.

### Deterministic tool and slash-command blocking

While the gate is active, block implementation tools and commands unless they are explicitly allowed by the brainstorming policy. Blocked examples include:

- file write/edit operations unrelated to the approved design spec
- shell commands that modify files or scaffold/build implementation
- agent, team, automation, and autonomous starts
- implementation-plan skills before spec approval
- project scaffolding or code-generation commands

Allowed examples include:

- read-only context exploration
- workflow checklist and milestone updates
- design discussion
- writing the approved design spec
- self-reviewing and fixing the spec document
- committing the spec document
- invoking `writing-plans` after user review approval

### Assistant response preflight

The runtime should add a conservative preflight/finalization check for assistant text while the gate is active. If the response contains high-confidence implementation intent before the gate is clear, the runtime should replace or interrupt it with a gate reminder and the next required brainstorming step.

High-confidence signals include direct statements such as “I’ll implement,” “I’ll edit,” “I’ll create the files,” code patches, implementation command sequences, or immediate transition to coding. The system should prefer safe false positives over accidental implementation.

### Gate-clear policy

The gate does not clear because the assistant says it is done. For `brainstorming`, it clears only when the required milestones are satisfied: design approved, spec written, spec committed, spec self-reviewed, and user review approved. After that, the only intended transition is the `writing-plans` skill.

## Milestone tracking

Use a hybrid milestone model: explicit runtime markers where possible and inference for obvious artifacts.

The v1 `brainstorming` milestones are:

1. `context_explored`
2. `visual_companion_decided`
3. `clarifying_questions_complete`
4. `approaches_proposed`
5. `design_approved`
6. `spec_written`
7. `spec_committed`
8. `spec_self_reviewed`
9. `user_review_approved`
10. `writing_plans_ready`

Explicit milestone recording should be available to command/runtime code. Inference should cover:

- `spec_written` from a write/edit under `docs/AutoByTaste/specs/YYYY-MM-DD-*-design.md`.
- `spec_committed` from a git commit that includes the spec path.
- `user_review_approved` from user text such as “approved,” “looks good,” “proceed,” or “start the plan,” but only after the spec is written and committed.
- `writing_plans_ready` when all prior brainstorming requirements are complete and the next allowed skill is `writing-plans`.

If evidence is missing, `/AutoByTaste status` should say exactly what remains, such as “waiting for spec commit” or “waiting for user review approval.” Ambiguous user approval should not clear the gate; the assistant should ask for explicit review approval.

## Frontend and event behavior

### TUI

`/status` and `/AutoByTaste status` should show the active skill, gate status, next required milestone, and whether implementation is blocked. The TUI header or status area may show a concise badge such as `AutoByTaste: brainstorming · gate active`.

### Web API

Runtime status/session endpoints should include a structured `AutoByTaste` object similar to:

```json
{
  "active": true,
  "skill": "brainstorming",
  "gate": "brainstorming_hard_gate",
  "status": "active",
  "next_required": "present_design",
  "blocked": true,
  "spec_path": ""
}
```

Streaming events should report gate activation, milestone changes, blocked actions, degraded discovery, and gate clearing.

### Flutter UI

Flutter runtime models should parse the `AutoByTaste` object and render a visible, non-intrusive active-mode indicator in conversation/runtime chrome. When a gate blocks an action, the UI should render the block as a normal status message with reason and next step. V1 only requires read-only status display, not milestone editing.

## Data flow

1. User runs `/AutoByTaste run brainstorming`.
2. Command layer parses arguments and calls the bundled AutoByTaste plugin.
3. Plugin returns composed prompt plus bundled skill metadata.
4. Command/runtime recognizes `brainstorming` as a bundled gated skill and activates `AutoByTastetate`.
5. Runtime injects or surfaces the skill guidance to the assistant conversation.
6. Runtime emits a `AutoByTaste_state_changed` event.
7. TUI, Web, and Flutter update from runtime/session state.
8. Explicit markers and inferred artifacts update milestones as brainstorming proceeds.
9. Runtime blocks implementation-like behavior until the gate policy is satisfied.
10. After spec write, commit, self-review, and user approval, runtime allows the transition to `writing-plans`.

## Error handling

- Missing bundled plugin: report “bundled AutoByTaste plugin unavailable” and the expected path.
- Missing skill asset: report the requested skill and available skill names when possible.
- Plugin JSON failure: report a normalized command error rather than a raw traceback by default.
- Gate conflict: explain the active skill and required next step before a new gated skill can start.
- Resume mismatch: preserve active gate state but mark discovery as degraded if assets are missing.
- Ambiguous approval: ask for explicit spec review approval and keep the gate active.
- Blocked implementation: report the blocked action and the next required milestone.

## Testing plan

Go tests should cover:

- `/AutoByTaste` payload parsing, including `status`.
- bundled skill list/load/run metadata and missing asset errors.
- activation of the `brainstorming` gate.
- persistence and resume of `AutoByTastetate`.
- deterministic tool/slash blocking while the gate is active.
- assistant response preflight for high-confidence implementation intent.
- milestone inference for spec write, spec commit, and user approval.
- `/status` and `/AutoByTaste status` output.
- Web API serialization of the `AutoByTaste` object and state-change events.

Flutter tests should cover runtime model parsing and badge/status rendering for active, blocked, awaiting-review, cleared, and degraded states.

Manual smoke tests should cover the full flow in TUI, Web, and Flutter: run brainstorming, observe active badge/status, attempt a blocked implementation action, write and commit a spec, approve it, and verify the transition to `writing-plans` is allowed.

## Future extensions

- User-local custom AutoByTaste skill directories.
- Conflict rules for bundled versus local skills.
- Generic workflow-gate declarations for plugins.
- Rich milestone visualization and manual correction UI.
- More gated AutoByTaste skills beyond `brainstorming`.
