# Built-In Team Agent Orchestrator Coordination Plan

Date: 2026-05-17

## Goal

Add a built-in TasteCode team orchestrator that coordinates the final stage of a team run after all lane agents finish. Today `team_create` launches and tracks lanes, and `team_get` derives aggregate status from agent manifests. The missing product behavior is a team-level coordinator that waits for lane completion, safely integrates isolated worktree changes, runs post-merge verification, synthesizes the result, and exposes that coordination state through `team_get`, `team_list`, autonomous, automation, TUI, and Flutter workforce views.

The orchestrator is the parent team runtime, not one of the worker lanes. Worker agents should keep their lane scope; the orchestrator owns cross-lane integration.

## Current State

Relevant implementation:

- `go/internal/runtime/handler_builtins.go`
  - `handleTeamCreateBuiltinWithDefaults` parses tasks, resolves routes, launches lanes with `tools.ExecuteAgent`, creates the `Team`, and returns the initial manifest data.
  - `handleTeamGetBuiltin` and `handleTeamListBuiltin` derive team status from lane manifests on demand.
- `go/internal/runtime/team_cron_registry.go`
  - `Team` persists `team_id`, `name`, `task_ids`, `agent_ids`, `status`, timestamps.
  - No persisted orchestration fields exist yet.
- `go/internal/runtime/team_status.go`
  - `buildTeamStatusSnapshot` loads lane manifests, result summaries, blockers, and conversation previews.
  - `aggregateTeamStatus` returns completed when every lane is completed.
- `go/internal/tools/agent.go`
  - Agent goroutines persist terminal lane status through `persistAgentTerminalStatus`.
  - Managed worktree lanes use `WorkspaceManaged`, `WorkspaceDir`, `WorkspaceRepo`, and `WorkspaceBranch` in the manifest.
- `go/internal/runtime/agent_runner.go`
  - Runtime-backed lanes already run real `ConversationRuntime` turns and persist session/live preview data.
- `go/internal/runtime/autonomous.go`
  - `waitAutonomousTeam` polls `team_get` until team status is terminal.

Design reference from GSD:

- `go/plugins/gsd/assets/workflows/execute-phase.md` treats the orchestrator as the single owner for post-wave merge, shared artifact updates, post-merge gates, and conflict handling.

## Non-Goals

- Do not make worker lanes merge their own worktree branches into the parent workspace.
- Do not count the orchestrator as a normal lane in `AgentCount`.
- Do not auto-mark a team successful when post-merge verification fails.
- Do not delete agent manifests by default.
- Do not introduce a broad UI redesign; expose enough fields for existing workforce surfaces to render coordination progress.

## Architecture

Add a runtime-owned `TeamOrchestrator` flow that starts after `TeamRegistry.Create` succeeds:

1. Team is created with worker `agent_ids`.
2. A background orchestrator goroutine is registered for that team.
3. The orchestrator polls or subscribes to agent manifests until all lanes are terminal.
4. If any lane failed or is unknown, orchestration records `skipped` or `failed` with lane blockers and does not merge.
5. If all lanes completed, orchestration safely merges managed worktree branches into the parent workspace.
6. The orchestrator runs a post-merge verification command set.
7. If verification passes, it writes a team synthesis report and marks orchestration `completed`.
8. If merge or verification fails, it records the failure and leaves enough evidence for manual recovery.

Prefer a small runtime package slice rather than folding everything into `handler_builtins.go`:

- New file: `go/internal/runtime/team_orchestrator.go`
- New tests: `go/internal/runtime/team_orchestrator_test.go`
- Focused additions to:
  - `go/internal/runtime/team_cron_registry.go`
  - `go/internal/runtime/team_status.go`
  - `go/internal/runtime/handler_builtins.go`
  - `go/internal/runtime/autonomous.go`

## Data Model

Extend `Team` with orchestration metadata while preserving backward compatibility for existing manifests:

```go
type TeamOrchestrationStatus string

const (
	TeamOrchestrationPending    TeamOrchestrationStatus = "pending"
	TeamOrchestrationWaiting    TeamOrchestrationStatus = "waiting"
	TeamOrchestrationMerging    TeamOrchestrationStatus = "merging"
	TeamOrchestrationVerifying  TeamOrchestrationStatus = "verifying"
	TeamOrchestrationSynthesizing TeamOrchestrationStatus = "synthesizing"
	TeamOrchestrationCompleted  TeamOrchestrationStatus = "completed"
	TeamOrchestrationSkipped    TeamOrchestrationStatus = "skipped"
	TeamOrchestrationFailed     TeamOrchestrationStatus = "failed"
)

type TeamOrchestration struct {
	Status           TeamOrchestrationStatus `json:"status,omitempty"`
	StartedAt        string                  `json:"started_at,omitempty"`
	CompletedAt      string                  `json:"completed_at,omitempty"`
	WorkspaceDir     string                  `json:"workspace_dir,omitempty"`
	CurrentActivity  string                  `json:"current_activity,omitempty"`
	ResultFile       string                  `json:"result_file,omitempty"`
	ResultSummary    string                  `json:"result_summary,omitempty"`
	MergedBranches   []string                `json:"merged_branches,omitempty"`
	SkippedBranches  []string                `json:"skipped_branches,omitempty"`
	Verification     *TeamVerificationResult `json:"verification,omitempty"`
	Error            string                  `json:"error,omitempty"`
	Warnings         []string                `json:"warnings,omitempty"`
}
```

Add `Orchestration TeamOrchestration` to `Team`.

Compatibility rules:

- Missing orchestration fields load as zero values and should be treated as `pending` for running teams, empty for old completed teams.
- Existing `team_get` response shape remains valid; add an optional `orchestration` object.
- `team_list` includes compact orchestration fields only, not a huge report body.

## Orchestrator Lifecycle

### Start

After this block in `handleTeamCreateBuiltinWithDefaults`:

```go
team := defaultTeamRegistry.Create(params.Name, taskIDs, agentIDs)
```

call a new helper:

```go
startTeamOrchestrator(defaultTeamRegistry, team, teamOrchestratorOptions{
	WorkspaceDir: resolvedTeamWorkspaceDir(params.Cwd, launches),
	Enabled:     true,
})
```

For tests, expose an installable hook similar to `tools.InstallAgentJobRunner`:

```go
func InstallTeamOrchestratorForTest(runner TeamOrchestratorRunner) func()
```

### Wait

The orchestrator should use a short poll loop over `tools.LoadAgentManifest(agentID)` for each lane. It should share the terminal classification already used by `team_status.go` so `team_get` and orchestration do not disagree about lane states.

Terminal conditions:

- `completed`: safe to consider for integration.
- `failed`: fail or skip orchestration, no merge.
- `unknown`: wait until timeout, then fail orchestration.
- team deleted: stop immediately and persist no further work.

Default timeout should come from workspace team-agent settings when available; otherwise use the existing autonomous timeout default path. Do not hang forever.

### Merge

Implement sequential merge of managed worktree branches only:

1. Load each completed agent manifest.
2. Include only manifests with:
   - `WorkspaceManaged == true`
   - non-empty `WorkspaceDir`
   - non-empty `WorkspaceBranch`
   - parent repo path available through `WorkspaceRepo` or inferred from the team workspace.
3. Before each merge:
   - verify the worktree path still exists;
   - verify branch exists;
   - reject uncommitted work inside the worker worktree;
   - reject deleted files unless explicitly allowed by a future flag;
   - snapshot orchestrator-owned files: `.planning/STATE.md`, `.planning/ROADMAP.md`, `.tastecode/settings.json`.
4. Merge branch into the parent workspace:

```bash
git -C <workspace> merge <branch> --no-ff --no-edit -m "chore: merge team agent <agent-id> (<branch>)"
```

5. Restore orchestrator-owned files after merge.
6. If a conflict occurs:
   - stop the merge sequence;
   - mark orchestration failed;
   - include branch, workspace, conflicted files, and recovery commands in `Team.Orchestration.Error`.

Do not call `team_delete` cleanup automatically after a successful merge in the first version. Leaving worktrees and branches in place makes recovery easier. Add cleanup as a separate explicit option later.

### Verify

Add a conservative verification command resolver:

1. If `.tastecode/settings.json` has a future `teamAgent.postMergeCommands`, run those.
2. Else if Go module exists under `go/`, run `go test ./...` from `go/`.
3. Else if root `go.mod` exists, run `go test ./...` from root.
4. Else if `package.json` exists and has a test script, run package-manager test.
5. Else mark verification as `skipped` with a clear reason.

Verification must:

- run after all merges;
- persist command, exit code, duration, and capped stdout/stderr;
- mark orchestration failed when a configured or detected test command fails;
- avoid huge log blobs in the team manifest.

### Synthesize

After successful merge and verification, write:

```text
~/.tastecode/teams/<team-id>-orchestration.md
```

Contents:

- team id/name/status;
- lane table with agent id, name, status, branch, result summary, blocker;
- merged branches;
- skipped branches;
- verification result;
- final coordinator summary.

The first implementation can synthesize deterministically from manifests. Do not require another LLM call. A later version can optionally use the main provider to produce a richer final narrative.

## API and UI Exposure

Update `teamStatusSnapshot`:

```go
Orchestration *teamOrchestrationSnapshot `json:"orchestration,omitempty"`
```

Expose:

- orchestration status;
- current activity;
- result summary;
- result file;
- merged/skipped branch counts;
- verification status;
- error/warnings.

Update Flutter runtime models only if the backend response is not already captured by flexible JSON fields. The visible UI can initially show:

- `Coordinating changes`
- `Merging worktrees`
- `Running post-merge checks`
- `Coordination failed`
- `Coordination complete`

The existing workforce panel can render this as a team-level row/header state without adding a fake agent.

## Task Plan

### Task 1: Persist Team Orchestration State

Status: planned.

Files:

- `go/internal/runtime/team_cron_registry.go`
- `go/internal/runtime/team_status.go`
- `go/internal/runtime/team_status_test.go`

Steps:

- [ ] Add `TeamOrchestrationStatus`, `TeamOrchestration`, and optional verification structs.
- [ ] Add `Orchestration TeamOrchestration` to `Team`.
- [ ] Add registry helpers:
  - `UpdateOrchestration(teamID string, fn func(*TeamOrchestration)) (Team, bool)`
  - `CompleteOrchestration(teamID string, result TeamOrchestration) (Team, bool)` if useful.
- [ ] Add `orchestration` to `team_get` and compact `team_list` snapshots.
- [ ] Add tests proving old team manifests without orchestration fields still load.

Acceptance:

- Existing team tests pass.
- `team_get` includes orchestration only when state exists or the team is actively coordinating.

### Task 2: Add Team Orchestrator Runner Skeleton

Status: planned.

Files:

- `go/internal/runtime/team_orchestrator.go`
- `go/internal/runtime/team_orchestrator_test.go`
- `go/internal/runtime/handler_builtins.go`

Steps:

- [ ] Define `TeamOrchestratorRunner` and default runner.
- [ ] Add a process-level install hook for tests.
- [ ] Start the orchestrator after team creation when at least one agent launched.
- [ ] Mark orchestration `waiting` immediately.
- [ ] Poll lane manifests until all are terminal, team is deleted, context timeout fires, or a failed lane appears.
- [ ] Persist `skipped` when any lane failed before merge.

Acceptance:

- A `team_create` test with simulated delayed agents eventually records orchestration `completed` or `skipped`.
- A failed lane prevents merge and records the failed agent id/reason.

### Task 3: Implement Safe Worktree Merge

Status: planned.

Files:

- `go/internal/runtime/team_orchestrator.go`
- `go/internal/runtime/team_orchestrator_test.go`

Steps:

- [ ] Add `collectMergeCandidates(team Team)`.
- [ ] Add git helper wrappers with command timeouts.
- [ ] Reject unmanaged/shared-workspace lanes for merge and list them under `skipped_branches`.
- [ ] Add deletion guard before merge.
- [ ] Snapshot and restore orchestrator-owned files.
- [ ] Merge branches sequentially.
- [ ] Persist merged branch metadata after every successful merge so progress survives process exit.
- [ ] Stop and record conflict details on first merge failure.

Acceptance:

- Managed worktree branches merge into the parent workspace in deterministic order.
- Failed merge leaves the repository in a recoverable state and marks orchestration failed.
- `.planning/STATE.md`, `.planning/ROADMAP.md`, and `.tastecode/settings.json` keep parent-workspace versions.

### Task 4: Add Post-Merge Verification

Status: planned.

Files:

- `go/internal/runtime/team_orchestrator.go`
- `go/internal/runtime/team_orchestrator_test.go`
- `go/internal/config/workspace_settings.go` if adding configurable commands in this pass.

Steps:

- [ ] Add `TeamVerificationResult`.
- [ ] Add verification command discovery.
- [ ] Run commands with bounded timeout.
- [ ] Cap stdout/stderr in persisted manifest.
- [ ] Mark orchestration failed when verification fails.
- [ ] Mark verification skipped when no safe command exists.

Acceptance:

- Passing verification marks orchestration ready for synthesis.
- Failing verification leaves merged changes in place but reports exact command and exit code.
- Timeout is reported distinctly from command failure.

### Task 5: Write Team Synthesis Report

Status: planned.

Files:

- `go/internal/runtime/team_orchestrator.go`
- `go/internal/runtime/team_status.go`
- `go/internal/runtime/team_orchestrator_test.go`

Steps:

- [ ] Build a deterministic report from team and agent manifests.
- [ ] Include lane summaries from `loadAgentResultSummary`.
- [ ] Write `~/.tastecode/teams/<team-id>-orchestration.md`.
- [ ] Persist `result_file` and capped `result_summary`.
- [ ] Mark orchestration `completed` only after report write succeeds.

Acceptance:

- Report exists after successful orchestration.
- `team_get` exposes `orchestration.result_file` and `orchestration.result_summary`.

### Task 6: Integrate Autonomous and Automation Wait Semantics

Status: planned.

Files:

- `go/internal/runtime/autonomous.go`
- `go/internal/runtime/automation.go`
- `go/internal/runtime/autonomous_test.go`
- `go/internal/runtime/automation_test.go`

Steps:

- [ ] Update `waitAutonomousTeam` so a completed team with active orchestration keeps waiting unless orchestration is terminal.
- [ ] Ensure automation does not mark a phase complete until orchestration is completed or explicitly skipped due to no merge candidates.
- [ ] Include orchestration state in autonomous status output.

Acceptance:

- `autonomous wait=true` returns after merge/verification/synthesis, not immediately after lanes complete.
- Automation phase completion does not race ahead of post-merge verification.

### Task 7: Surface Coordination in Workforce UI

Status: planned.

Files:

- `go/internal/tui/workforce.go`
- `go/internal/webui/server.go`
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart`

Steps:

- [ ] Add orchestration fields to workforce API output.
- [ ] Render team-level coordination state in TUI workforce lines.
- [ ] Render team-level coordination state in Flutter workforce header/panel.
- [ ] Avoid treating orchestration as another agent row.

Acceptance:

- During post-lane coordination, UI shows team is still active.
- Failed merge or verification appears as a team-level issue.

### Task 8: Documentation and Recovery Guide

Status: planned.

Files:

- `docs/team-agent.md`
- `docs/team-agent-go-runtime.md`
- `go/docs/multi-agent-flow.md`

Steps:

- [ ] Document that the built-in orchestrator owns post-lane merge, verification, and synthesis.
- [ ] Document which changes are merged automatically and which are skipped.
- [ ] Document recovery steps for merge conflicts and verification failures.
- [ ] Update the current-status language that says team-level result synthesis is only future work.

Acceptance:

- User-facing docs answer: “after agents are done, what coordinates changes?”
- Runtime docs match implemented behavior.

## Testing Strategy

Run focused tests first:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime -run 'Team.*Orchestrat|TeamCreate|Autonomous|Automation' -count=1
```

Then run package tests:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/runtime ./internal/tools -count=1
```

Before shipping Go runtime changes:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./... -count=1
```

For Flutter UI changes, run existing focused tests under `clients/flutter/tastecode_ui` for runtime models and workforce rendering.

## Risks

- Auto-merging agent branches can surprise users if workers touched overlapping files. Mitigation: merge sequentially, stop on first conflict, expose recovery commands, and keep worktrees.
- Verification can be expensive. Mitigation: configurable commands and bounded timeout.
- Process restart during orchestration can leave teams in `waiting` or `merging`. Mitigation: persist progress after every stage and add a future `team_orchestrate` retry tool if needed.
- Existing dirty worktrees can make merges unsafe. Mitigation: reject dirty worker worktrees and dirty parent workspace unless a later explicit force option is added.

## Open Follow-Ups

- Add explicit `team_orchestrate` / `team_retry_orchestration` tool for manual retry after conflict resolution.
- Add `team_cleanup` separate from `team_delete` to remove merged worktrees and branches.
- Add optional LLM-based synthesis after deterministic report generation.
- Add user-configurable merge policy: `never`, `managed_worktrees`, `ask`, `auto`.
