# Project-Scoped AutoByTaste UI and Runtime Design

## Summary

TasteCode should improve AutoByTaste support by making AutoByTaste workflows project-scoped, visible in the Flutter UI, and controllable through validated runtime/gateway APIs. The first version focuses on bundled AutoByTaste only, especially the `brainstorming` hard-gate workflow. It adds a server-side AutoByTaste workflow service, authenticated gateway endpoints, SSE state updates, and a persistent right-side AutoByTaste panel in the UI.

The goal is to stop treating AutoByTaste workflows as only chat text or slash-command prompts. The UI should show the active workflow, gate status, next required step, milestone checklist, evidence, warnings, and action buttons. The runtime/gateway layer should own truth and validation so invalid milestone transitions cannot bypass the workflow gate.

## Goals

- Maintain one active AutoByTaste workflow state per project/workspace.
- Support bundled AutoByTaste only in v1, with `brainstorming` as the first hard-gated workflow.
- Expose a stable authenticated gateway API for AutoByTaste state and actions.
- Stream AutoByTaste state changes to the UI with SSE.
- Add a persistent right-side Flutter AutoByTaste panel.
- Let the UI start/bootstrap a workflow, run bundled skills, request milestone transitions, and approve user review gates.
- Validate all milestone transitions server-side.
- Preserve hard-gate integrity: impossible transitions are rejected even if directly requested through the API.
- Keep extension points for later external plugin workflow metadata without allowing external plugins to enforce gates in v1.

## Non-goals

- Allowing external plugins to define or enforce AutoByTaste gates in v1.
- Replacing slash-command AutoByTaste flows everywhere at once.
- Building a full visual workflow editor.
- Implementing cloud synchronization for AutoByTaste state.
- Supporting multiple simultaneous active workflows per project.
- Making Flutter infer workflow truth from chat text.
- Adding polling fallback for AutoByTaste state updates in v1.

## Existing context

The Go runtime already has `runtime.AutoByTastetate`, brainstorming milestones, gate status, artifact inference from tool results, and user approval inference. The Flutter UI already has a AutoByTaste mode with helpers that generate `/AutoByTaste` prompts. The gateway already exposes authenticated project, session, file, tool, and SSE runtime APIs.

This design builds on those pieces but adds a clearer project-scoped workflow boundary. The UI consumes structured state and events instead of parsing conversation output. The gateway/runtime layer validates transitions and publishes state changes.

## Architecture

Add a project-scoped AutoByTaste workflow layer behind the local gateway. The central unit is a `AutoByTasteervice` that owns one active bundled AutoByTaste workflow per project/workspace.

The service exposes operations to:

- Get the current project AutoByTaste state.
- Start or bootstrap a bundled workflow.
- Run a bundled AutoByTaste skill.
- Request a milestone transition.
- Approve the user review gate.
- Subscribe to project AutoByTaste state events.

The service should reuse the existing `runtime.AutoByTastetate` concepts: skill, source type, gate, status, blocked flag, milestones, next required step, spec path, spec commit, messages, and timestamps. It may wrap or adapt the runtime model for gateway/UI JSON, but there should be one clear server-side source of truth per project.

The gateway adds authenticated REST and SSE endpoints under project paths. Suggested endpoints:

- `GET /api/gateway/projects/{projectID}/AutoByTaste`
- `POST /api/gateway/projects/{projectID}/AutoByTaste/start`
- `POST /api/gateway/projects/{projectID}/AutoByTaste/run`
- `POST /api/gateway/projects/{projectID}/AutoByTaste/milestones`
- `POST /api/gateway/projects/{projectID}/AutoByTaste/approve`
- `GET /api/gateway/projects/{projectID}/AutoByTaste/events`

The Flutter UI adds a persistent right-side AutoByTaste panel when AutoByTaste mode is active or the selected project has an active AutoByTaste workflow. The panel renders the current state and sends action requests through the API. State changes arrive over SSE as full state snapshots.

Plugin runtime scope is intentionally narrow. In v1, only bundled AutoByTaste can define workflow gates, milestones, and validation rules. External plugin workflow support is limited to future-compatible boundaries and should not enforce gates yet.

## Components

### AutoByTasteervice

`AutoByTasteervice` coordinates project workflow state and validation. It should provide methods shaped like:

- `GetProjectState(ctx, projectID)`
- `StartProjectWorkflow(ctx, projectID, skill, args)`
- `RunProjectSkill(ctx, projectID, skill, args)`
- `RequestMilestone(ctx, projectID, milestone, note, evidence)`
- `ApproveUserReview(ctx, projectID, note)`
- `SubscribeProject(ctx, projectID)`

The service owns validation rules, updates state, records audit events for state-changing actions, and publishes SSE-friendly events. It should be testable without HTTP or Flutter.

### AutoByTasteWorkflowCatalog

A bundled-only workflow catalog defines supported workflows and validation metadata. For v1, it must include `brainstorming` with ordered milestones and prerequisite rules. It can also expose metadata for common bundled skills such as `writing-plans`, `test-driven-development`, and `systematic-debugging`, but only `brainstorming` needs hard-gate workflow validation in the first slice.

The catalog should provide extension points for later external plugin metadata, but v1 validation must only trust bundled workflow definitions.

### AutoByTasteRepository

State should persist per project. The design target is repository-backed persistence so the panel can survive UI reloads and session changes. The implementation can choose the least disruptive backing store, but service code should depend on a repository interface rather than a specific database.

A minimal repository interface needs to load and save the current AutoByTaste state for a project. Later versions can add workflow history.

### Gateway handlers

Gateway handlers stay thin. They authenticate paired devices, parse project ids and JSON bodies, call `AutoByTasteervice`, convert validation failures into structured errors, and stream SSE events. Every state-changing action should produce an audit event with actor/device, project id, action, result, and safe details.

### Flutter models and API client

Flutter gets typed models for:

- AutoByTaste state.
- Workflow status.
- Milestones.
- Validation errors.
- SSE events.
- Available bundled actions.

The API client fetches the initial state, sends action requests, and opens the project AutoByTaste SSE stream.

### Right-side AutoByTaste panel

The panel shows active skill, gate status, blocked or cleared state, next required step, milestone checklist, spec path and commit when known, warnings, and action buttons. It sends milestone/action requests but does not decide final state locally.

## Data flow

### Initial project load

When a project opens, the UI fetches `GET /api/gateway/projects/{projectID}/AutoByTaste`. If no workflow exists, the response returns an inactive state plus available bundled workflow actions. The panel can show start options instead of an error.

### Starting or running a workflow

The UI calls `POST /AutoByTaste/start` for bootstrap-style activation and `POST /AutoByTaste/run` for a selected bundled skill with optional args/context.

The service validates that the skill is bundled and supported. Starting `brainstorming` creates or updates project state, activates the brainstorming hard gate, initializes milestones, records an audit event, and publishes a state-changed SSE event. Running non-gated bundled skills can publish an action event and return a generated command/prompt if direct runtime invocation is not yet available.

### Milestone requests

The UI sends a milestone request with a milestone name, optional user note, and optional evidence. The service validates the request through the workflow catalog.

For brainstorming, milestones must follow prerequisites. The service rejects attempts to mark `design_approved` before `approaches_proposed`. It rejects `user_review_approved` until the spec is written, committed, and self-reviewed.

Accepted requests update state and publish SSE. Rejected requests return a structured validation error such as `409 AutoByTaste_milestone_blocked`, including the next required milestone, missing prerequisites, and a safe user-facing message. The UI keeps the current state, shows a panel warning, and may append a chat/system event with the explanation.

### Artifact milestones

Some milestones require evidence and should not be simple checklist toggles. `spec_written`, `spec_committed`, and `spec_self_reviewed` are artifact milestones. They can be updated by runtime/tool inference or explicit API calls only when evidence is supplied or detectable.

Evidence examples:

- A spec path under `docs/AutoByTaste/specs/` for `spec_written`.
- A commit hash associated with the spec for `spec_committed`.
- A self-review note or runtime/tool inference for `spec_self_reviewed`.

### Live updates

The panel uses `GET /AutoByTaste/events` SSE. Events include full state snapshots so the Flutter client can stay simple and recover from missed intermediate state.

Event types:

- `AutoByTaste_state_changed`
- `AutoByTaste_validation_failed`
- `AutoByTaste_action_started`
- `AutoByTaste_action_completed`

Since SSE is the selected v1 update path, polling fallback is not required. The UI should show a disconnected/stale state if the stream fails. A manual refresh action is acceptable.

## UI behavior

The Flutter app shows a persistent right-side AutoByTaste panel when the app is in AutoByTaste mode or when the selected project has an active AutoByTaste workflow.

The panel has four areas.

### Header and status

The header shows:

- Active skill name.
- Gate/status badge: inactive, active, awaiting user review, or cleared.
- Blocked/allowed indicator.
- Next required step.

### Actions

The action area supports:

- Start/bootstrap AutoByTaste workflow.
- Run a bundled skill, especially `brainstorming`.
- Approve user review when the service reports that approval is valid.
- Optionally trigger `writing-plans` after the gate is cleared. The implementation plan may choose whether this is a button or a generated prompt.

### Milestone checklist

The checklist shows ordered brainstorming milestones with completed, active, and blocked states. User-confirmation milestones can have buttons when prerequisites are satisfied. Blocked milestones should be disabled or clearly marked with a tooltip or reason.

### Evidence and warnings

The panel shows spec path and commit hash when known. It also shows the last validation error or rejected milestone reason. Complex rejections can optionally create a chat/system event so the assistant can explain what prerequisite is missing.

The UI can show optimistic loading indicators, but final workflow state always comes from the service response or SSE event.

## Validation and errors

Validation must be deterministic and server-side. The runtime/gateway layer must reject impossible transitions even if the UI enables a button by mistake or another client calls the API directly.

Structured error codes:

- `AutoByTaste_not_configured`: service unavailable or not wired.
- `project_not_found`: unknown project id.
- `AutoByTaste_skill_unsupported`: requested skill is not bundled or supported in v1.
- `AutoByTaste_workflow_conflict`: another active workflow blocks starting a new one.
- `AutoByTaste_milestone_unknown`: invalid milestone name.
- `AutoByTaste_milestone_blocked`: prerequisites are missing.
- `AutoByTaste_evidence_required`: artifact milestone needs spec path, commit hash, or self-review evidence.
- `AutoByTaste_event_stream_failed`: SSE stream setup failed.

Error responses should include a stable code, message, request id, and safe details such as missing prerequisites or next required milestone. Sensitive internals should not be exposed.

## Security and plugin boundary

All AutoByTaste gateway endpoints require paired-device authentication. Requests are project-scoped and cannot mutate another project's state without that project id.

V1 does not let external plugins define gate logic or validation rules. Bundled workflows are trusted repository code/config. External plugin support should be limited to future-compatible metadata boundaries until a separate design handles plugin trust, validation, and UI safety.

Every state-changing AutoByTaste action should be audit logged with actor/device, project id, action, result, request id, and safe details.

## Testing plan

Server-side tests should cover:

- Bundled workflow catalog includes brainstorming milestones in the expected order.
- Starting a project workflow initializes project-scoped state.
- Unsupported external or non-bundled skills are rejected.
- Valid milestone transitions are accepted.
- Out-of-order milestones are rejected with missing prerequisites.
- Artifact milestones require evidence.
- User review approval is rejected until spec written, committed, and self-reviewed are complete.
- User review approval clears the hard gate and marks `writing_plans_ready`.
- Project A and project B have independent AutoByTaste states.
- SSE subscribers receive full state snapshots after state changes.
- Gateway handlers enforce auth and return structured validation errors.
- Audit events are recorded for start, run, milestone, and approval actions.

Flutter tests should cover:

- JSON parsing for AutoByTaste state, milestones, events, and validation errors.
- Panel helper logic for labels, badges, enabled/disabled controls, and warning text.
- Action request methods send the expected HTTP requests.
- SSE event handling updates local panel state.
- Rejected milestone responses preserve previous state and surface warning text.
- The AutoByTaste panel appears for AutoByTaste mode or active workflow state.

Manual smoke test:

1. Start the local gateway and pair/authenticate the UI.
2. Open a project.
3. Switch the UI to AutoByTaste mode.
4. Start brainstorming from the panel.
5. Mark valid milestones in order.
6. Try an invalid milestone and confirm warning/chat event behavior.
7. Provide spec evidence milestones.
8. Approve user review and confirm the gate clears.
9. Confirm SSE updates the panel without refreshing.

## Implementation boundaries

The implementation should be small enough for one follow-up implementation plan if it is broken into server and UI tasks. It should not refactor unrelated plugin, runtime, or Flutter systems. It should keep files focused: workflow catalog and validation separate from HTTP handlers, repository separate from service logic, and Flutter models/client separate from panel rendering.

The first implementation may adapt existing `runtime.AutoByTastetate` rather than inventing a duplicate model. Any adaptation should preserve a stable gateway/UI JSON contract and keep project scoping explicit.
