# Team Agent Implementation in the Go Runtime

This document explains how the Go runtime implements team agents: how the tool
API is exposed, how a `team_create` call becomes multiple agent lanes, where
state is persisted, how status is aggregated, and how the built-in coordinator
integrates lane results after agents finish.

For a higher-level product and contributor overview, see [`docs/team-agent.md`](./team-agent.md).

## Purpose

A team is a runtime-managed group of parallel sub-agent lanes. Each lane is backed by an agent manifest and, usually, an isolated workspace. The runtime exposes team tools so a conversation can:

- create multiple task lanes at once,
- route each lane to an appropriate model/provider,
- track per-lane status and conversation previews,
- aggregate lane status into a team status,
- coordinate completed lanes through merge, verification, and synthesis,
- retry coordination or clean up managed worktrees explicitly,
- delete the team, cancel active lanes, and clean up managed worktrees.

The implementation is intentionally split between two layers:

1. `go/internal/runtime`: builtin tool handling, team registry, routing, status aggregation, roadmap-derived team creation.
2. `go/internal/tools`: low-level agent spawning, manifests, lane lifecycle events, workspace isolation.

## Key Files

| File | Role |
| --- | --- |
| `go/internal/runtime/mvp_tool_specs.go` | Declares JSON schemas and permissions for the team tools. |
| `go/internal/runtime/tool_registry.go` | Dispatches builtin tool calls to team handlers. |
| `go/internal/runtime/handler_builtins.go` | Implements create/list/get/delete/orchestrate/cleanup handlers, planning-roadmap helpers, and route application helpers. |
| `go/internal/runtime/team_cron_registry.go` | Defines `Team`, `TeamStatus`, and `TeamRegistry`; persists team manifests under `~/.tastecode/teams`. |
| `go/internal/runtime/team_status.go` | Builds status snapshots by loading agent manifests and conversation previews. |
| `go/internal/runtime/team_orchestrator.go` | Coordinates completed lanes through managed worktree merges, post-merge verification, and synthesis. |
| `go/internal/runtime/team_cleanup.go` | Removes managed git worktrees and branches during team cleanup. |
| `go/internal/runtime/agent_routing.go` | Resolves model/provider routing for an agent input in a workspace. |
| `go/internal/tools/agent.go` | Defines `AgentInput`, `AgentOutput`, `AgentStore`, agent manifest persistence, goroutine launch, and workspace isolation. |

## Public Tool Surface

The runtime exposes six team tools through `mvp_tool_specs.go` and dispatches
them in `tool_registry.go`:

- `team_create`: danger-full permission. Creates task records and launches agent lanes. If `tasks` is empty, it can derive lanes from `.planning/ROADMAP.md`.
- `team_list`: read-only permission. Lists all teams with aggregate status.
- `team_get`: read-only permission. Returns one team snapshot including lane metadata and conversation previews.
- `team_orchestrate`: danger-full permission. Starts or retries the built-in coordinator for an existing team.
- `team_cleanup`: danger-full permission. Cleans managed worktrees and, when requested, lane files without deleting the team record.
- `team_delete`: danger-full permission. Cancels active lanes, stops orchestration, deletes the team, and cleans up managed worktrees.

The `team_create` schema accepts either inline task prompts or existing task IDs. Each task can include routing/workspace hints such as:

- `name`
- `description`
- `prompt`
- `task_id`
- `subagent_type`
- `responsibility`
- `privacy`
- `model`
- `provider`
- `base_url` / `baseURL`
- `merge_policy` / `mergePolicy`
- `required_capabilities`
- `preferred_capabilities`
- `isolate_workspace`
- `workspace_dir`

`merge_policy` is explicit coordinator intent. Use `none` for review, research,
planning, architecture, QA, and summary lanes that should only feed the final
synthesis; use `auto` for optional write lanes where no diff should skip
cleanly; use `required` for lanes whose branch must merge for the team to
complete correctly. Older manifests without this field still fall back to the
runtime's read-only classification.

## Creation Flow

The main creation entry point is `handleTeamCreateBuiltin` in `handler_builtins.go`.

High-level flow:

1. Parse the JSON input into `name`, `tasks`, `cwd`, `planning_dir`, and optional `phase`.
2. Convert each task object into a `teamAgentLaunch` record.
3. For inline prompts, create task records in `defaultTaskRegistry`.
4. For existing `task_id` entries, load the existing task from `defaultTaskRegistry` and reuse its prompt/description.
5. If no tasks were supplied, call `buildPlanningTeamLaunches` to derive lanes from `.planning/ROADMAP.md`.
6. Generate a team name if none was supplied.
7. For each launch record:
   - build a `tools.AgentInput`,
   - apply routing hints and route resolution,
   - call `tools.ExecuteAgent`,
   - collect returned `agent_id` and manifest metadata.
8. Create a `Team` in `defaultTeamRegistry` with the task IDs and agent IDs.
9. Assign the team ID back to known task records.
10. Return JSON containing the team ID, task IDs, agent IDs, initial agent manifest paths, and warnings.

In pseudocode:

```go
for _, launch := range launches {
    agentInput := tools.AgentInput{
        Description:      description,
        Prompt:           launch.Prompt,
        IsolateWorkspace: launch.Isolate,
    }

    // Copy optional name, model, provider, capabilities, workspace, etc.
    routeDecision, routeWarnings := resolveTeamAgentRoute(launch)
    if routeDecision != nil {
        applyTeamRouteToAgentInput(&agentInput, *routeDecision)
    }

    agent, err := tools.ExecuteAgent(agentInput)
    agentIDs = append(agentIDs, agent.AgentID)
}

team := defaultTeamRegistry.Create(params.Name, taskIDs, agentIDs)
```

## Roadmap-Derived Teams

When `team_create` receives no explicit tasks, the runtime tries to build lanes from planning artifacts:

- `resolvePlanningDir` locates the `.planning` directory from `cwd` and/or `planning_dir`.
- `buildPlanningTeamLaunches` reads `.planning/ROADMAP.md`.
- `parsePlanningRoadmapPhases` extracts phases, optionally filtered by `phase`.
- Each selected phase becomes one `teamAgentLaunch` with:
  - a generated prompt referencing the roadmap phase,
  - `Responsibility: "implement"`,
  - `WorkspaceDir` set to the workspace root,
  - `Isolate: true`.

If the roadmap cannot be read, fallback planning launch logic can create a fallback lane using available planning context.

## Model and Provider Routing

Team creation supports both explicit model overrides and automatic routing.

Routing is implemented by:

- `resolveTeamAgentRoute` / `applyTeamRouteToAgentInput` in `handler_builtins.go`, and
- `routeAgentInputForWorkspace` in `agent_routing.go`.

The routing request is built from lane metadata:

- responsibility,
- subagent type,
- lane name,
- description,
- prompt,
- privacy hint,
- required/preferred capabilities,
- explicit provider/model/base URL.

The resolver returns a decision containing the selected provider/model/base URL, model entry ID, selection reason, capabilities, and fallback chain. This data is copied into `tools.AgentInput` and later persisted in each `AgentOutput` manifest.

## Agent Lane Launching

Low-level lane launch happens in `go/internal/tools/agent.go`.

`tools.ExecuteAgent` creates a default `AgentRegistry`, whose `AgentStore.ExecuteAgent` method:

1. Validates that `description` and `prompt` are non-empty.
2. Creates a unique agent ID.
3. Resolves the agent store directory, normally `~/.tastecode/agents`.
4. Prepares the lane workspace.
5. Builds output and manifest file paths:
   - `~/.tastecode/agents/<agent-id>.md`
   - `~/.tastecode/agents/<agent-id>.json`
6. Normalizes subagent type, name, model, provider, and base URL.
7. Writes an initial Markdown task file.
8. Writes an initial JSON manifest with `status: "running"` and `derivedState: "working"`.
9. Stores the agent in memory.
10. Starts a goroutine to run the agent job.
11. Immediately returns the initial `AgentOutput` to the team creation handler.

The goroutine records lifecycle events and then calls `runAgentJob`. `runAgentJob` delegates to the process-wide `AgentJobRunner`, which defaults to `runAgentStore`.

Current important detail: `runAgentStore` is currently a stub/simulation point:

```go
func runAgentStore(_ *AgentStore, job *AgentJob) error {
    _ = job.SystemPrompt
    _ = job.AllowedTools
    return nil
}
```

So the surrounding runtime already implements team orchestration, metadata, routing, persistence, status, and cleanup, while real sub-agent conversation execution should be connected by replacing or expanding the `AgentJobRunner` implementation.

Tests can replace the runner via `tools.InstallAgentJobRunner`, which is why team and automation tests can deterministically simulate lane completion.

## Workspace Isolation

Workspace preparation is handled by `prepareAgentWorkspace` in `agent.go`.

Behavior:

- If `isolate_workspace` is false or omitted, the lane uses the shared current workspace unless a provided workspace is used.
- If `isolate_workspace` is true, the runtime tries to create a git worktree:
  - branch: `tastecode/agent-<agent-id>`
  - directory: `~/.tastecode/worktrees/<agent-id>` relative to the agent store parent
- If worktree creation fails, the manifest stores a workspace note and falls back to the shared/provided workspace.
- Setting `TASTECODE_AGENT_WORKTREE=off` disables worktree isolation.

`team_delete` later calls `cleanupTeamManagedWorktrees`, which loads each agent manifest and removes managed worktrees with:

```sh
git worktree remove --force <workspace_dir>
git branch -D <workspace_branch>
```

Cleanup warnings are returned instead of making deletion completely fail in common partial-cleanup cases.

## Persistence Model

There are two persisted state stores.

### Team manifests

`TeamRegistry` stores teams in memory and persists each team to:

```text
~/.tastecode/teams/<team-id>.json
```

A `Team` contains:

- `team_id`
- `name`
- `task_ids`
- `agent_ids`
- `status`
- optional `orchestration` metadata, including coordinator status, current
  activity, merged/skipped branches, verification result, result file, and
  result summary, warnings, and lifecycle events
- `created_at`
- `updated_at`

`NewTeamRegistry` loads persisted team JSON files at startup, so team metadata survives process restarts.

The team orchestrator writes its deterministic synthesis report to:

```text
~/.tastecode/teams/<team-id>-orchestration.md
```

### Agent manifests

`AgentStore` writes each lane to:

```text
~/.tastecode/agents/<agent-id>.json
~/.tastecode/agents/<agent-id>.md
```

The JSON manifest includes routing metadata, workspace metadata, status, timestamps, lane events, blockers, and output paths. Team status is derived from these manifests, so teams can recover lane status after the in-memory agent store is gone.

## Status Aggregation

`team_get` and `team_list` call `buildTeamStatusSnapshot` in `team_status.go`.

For each `agent_id` on the team, it:

1. Loads the agent manifest via `tools.LoadAgentManifest`.
2. Normalizes the agent status.
3. Counts the lane as running, completed, failed, or unknown.
4. Adds routing/workspace/lifecycle metadata to the response.
5. Loads a short conversation preview.

The aggregate team state is computed by `aggregateTeamStatus`:

- if the team is deleted, keep `deleted`,
- if any required lane failed and was not covered by recovery, team is `failed`,
- if orchestration completed with recovery attempts, the team can report
  `completed` even though the original failed lane remains in the audit trail,
- if all lanes completed, team is `completed`,
- if any lane is running/completed or the stored status is created/running, team is `running`,
- if only unknown statuses remain, team is `failed`.

`aggregateTeamStatusWithOrchestration` keeps the team `running` while the
team-level coordinator is waiting, recovering, merging, verifying, or
synthesizing. If orchestration fails after all required lane work is complete,
the team remains `completed` and the failed coordination metadata stays on
`orchestration` for retry through `team_orchestrate`. If required lane work is
still uncovered, the team reports `failed`.

Conversation previews are loaded from either:

- `<agent-id>.session.jsonl`, if available, or
- `<agent-id>.conversation.json`, as a live preview fallback.

Only the last few non-empty messages are returned, with text compacted and truncated.

## Lifecycle States

Team states are defined by `TeamStatus`:

- `created`
- `running`
- `completed`
- `failed`
- `deleted`

Agent lane statuses come from `AgentOutput.Status`, currently initialized as `running` and eventually persisted as `completed` or `failed` by `persistAgentTerminalStatus`.

Team orchestration statuses are:

- `pending`
- `waiting`
- `recovering`
- `merging`
- `verifying`
- `synthesizing`
- `completed`
- `skipped`
- `failed`

The built-in orchestrator is the parent team runtime. It is not counted as an
agent lane. When a required lane fails, it records a `recovery_attempts` entry,
spawns a backup agent for the same failed task, and marks `task_coverage` as
covered only when the backup completes. It merges completed managed worktree
branches according to each lane's `merge_policy`: `none` skips merge and feeds
only synthesis, `auto` first checks branch diff and skips no-op branches, and
`required` must merge successfully. If no branch is merged, post-merge
verification is skipped and the coordinator goes directly to synthesis.
Review-only teams therefore synthesize results even when the parent workspace is
dirty, while write-intent merges still reject dirty worktrees or dirty parent
repositories. Conflicts or verification failures are recorded in the team
orchestration metadata.

## Deletion Flow

`team_delete`:

1. Looks up the team in `defaultTeamRegistry`.
2. Deletes/removes the persisted team manifest.
3. Cancels the active team orchestrator, if any.
4. Cancels active agent goroutines for the team's lane IDs.
5. Attempts to clean up managed worktrees for each agent.
6. Deletes lane output, manifest, session, and conversation files only when
   `delete_agent_files` is true.
7. Returns the deleted team metadata plus cancellation counts and cleanup
   warnings.

`team_cleanup` runs the same managed worktree and optional lane-file cleanup
without deleting the team record. Deleting a team does not delete agent
manifests by default, preserving lane audit data.

## Extension Points

The main extension points are:

1. `AgentJobRunner` in `tools/agent.go`, which receives a cancellable
   `job.Context` and writes lane summaries through `job.Result`.
2. `team_orchestrate`, which retries the parent coordinator after manual
   conflict or verification fixes.
3. `teamAgent.postMergeCommands` in `.tastecode/settings.json`, which overrides
   discovered post-merge verification with explicit shell commands joined by
   `&&`.
4. `team_cleanup` and `team_delete.delete_agent_files`, which control whether
   lane audit artifacts are retained or removed.

Related future improvements include richer per-team execution history and more
explicit status transitions, while keeping the current registry, manifest,
routing, worktree isolation, and UI status contracts stable.

## Minimal Example

A minimal `team_create` request:

```json
{
  "name": "runtime-docs-team",
  "tasks": [
    {
      "name": "inspect-runtime",
      "prompt": "Inspect the Go runtime team implementation and summarize the key files.",
      "responsibility": "research",
      "merge_policy": "none",
      "isolate_workspace": true
    },
    {
      "name": "write-docs",
      "prompt": "Write developer documentation for how team agents work in the Go runtime.",
      "responsibility": "docs",
      "merge_policy": "required",
      "isolate_workspace": true
    }
  ]
}
```

The response includes a `team_id`, `task_ids`, `agent_ids`, and manifest paths. Later calls to `team_get` can inspect aggregate status and each lane's manifest-backed metadata.
