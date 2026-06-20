# Team Agents in TasteCode

Team Agents are TasteCode's runtime-managed way to split one objective into
parallel agent lanes. A team is the control-plane object. Each lane is a
background agent with its own task prompt, routing metadata, workspace choice,
manifest, lifecycle events, and status.

Use this document for product and contributor orientation. For lower-level Go
runtime implementation details, see
[`docs/team-agent-go-runtime.md`](./team-agent-go-runtime.md).

## Current Status

TasteCode currently has the control plane for Team Agents:

- `team_create`, `team_list`, `team_get`, `team_orchestrate`,
  `team_cleanup`, and `team_delete` builtin tools.
- `autonomous` and `automation` flows that launch teams through `team_create`.
- Model/provider routing metadata per lane.
- Optional git worktree isolation per lane.
- Team and agent manifest persistence under `~/.tastecode`.
- A built-in team orchestrator that waits for lanes to finish, launches backup
  agents for failed required lanes, honors per-lane `merge_policy`, merges only
  write-intent managed worktree branches, skips summary-only lanes, runs conservative
  post-merge verification, and writes a team synthesis report.
- Workforce status rendering in the terminal and Flutter UI.
- Workspace settings schema and UI fields for Team Agent defaults.

The runtime installs a Go-backed `AgentJobRunner` from
`go/internal/runtime/agent_runner.go`, so built-in lanes run nested
`ConversationRuntime` turns when the runtime package is initialized. The lower
level `go/internal/tools/agent.go` fallback runner remains a minimal stub for
standalone tools-package use and tests that replace the runner.

## When to Use a Team

Team Agents fit tasks that can be split into independent lanes:

- codebase mapping plus implementation plus verification,
- parallel research or design alternatives,
- docs and QA running alongside implementation,
- roadmap phase execution from `.planning/ROADMAP.md`,
- autonomous cowork mode where TasteCode chooses default lanes.

Avoid teams when the work is strictly sequential, when every lane must edit the
same small file, or when a human decision is required before any useful lane can
start.

## Core Concepts

| Concept | Meaning |
| --- | --- |
| Team | A persisted group of lane agent IDs and task IDs. Stored as `~/.tastecode/teams/<team-id>.json`. |
| Lane | One spawned background agent. Stored as `~/.tastecode/agents/<agent-id>.json` and `<agent-id>.md`. |
| Task | A prompt/description record created inline or referenced by `task_id`. |
| Responsibility | Routing hint such as `research`, `implement`, `qa`, `review`, `docs`, or `debug`. |
| Privacy | Routing hint such as `local_only`, `allow_cloud`, or `cloud_preferred`. |
| Workspace mode | Shared workspace, provided workspace, or managed git worktree. |
| Workforce | UI-facing status snapshot built from teams and agent manifests. |

## Entry Points

### Direct team creation

`team_create` accepts inline tasks, existing task IDs, or no tasks. When no
tasks are supplied it tries to derive lanes from `.planning/ROADMAP.md`.

```json
{
  "name": "checkout-refactor",
  "tasks": [
    {
      "name": "map",
      "description": "Find checkout entry points and risk areas.",
      "prompt": "Map the checkout flow and list files likely to change.",
      "subagent_type": "Explore",
      "responsibility": "research",
      "merge_policy": "none",
      "isolate_workspace": true
    },
    {
      "name": "implement",
      "description": "Implement the checkout refactor.",
      "prompt": "Apply the checkout refactor using the mapped entry points.",
      "responsibility": "implement",
      "merge_policy": "required",
      "isolate_workspace": true
    },
    {
      "name": "verify",
      "description": "Validate checkout behavior.",
      "prompt": "Run focused validation and report failures or residual risk.",
      "subagent_type": "verification",
      "responsibility": "qa",
      "merge_policy": "none",
      "isolate_workspace": true
    }
  ]
}
```

`merge_policy` controls how the coordinator handles a completed lane:
`none` means summarize the lane result without merging a worktree, `auto` means
merge only when the lane branch has meaningful diff, and `required` means merge
or fail coordination. If omitted, read-only responsibilities such as research,
architecture, planning, QA, review, and summary default to `none`; implement,
debug, and docs default to `required`.

The response includes `team_id`, `task_ids`, `agent_ids`, lane metadata,
manifest paths, and warnings.

### Autonomous mode

The `autonomous` builtin wraps `team_create` for an end-to-end objective. If
lanes are omitted, it builds default lanes such as `explore`, `implement`,
`verify`, `docs`, and `review`, bounded by detected agent lane parallelism.

Useful inputs include:

- `objective`
- `lane_count`
- `lanes`
- `provider`, `model`, `base_url`
- `privacy`
- `isolate_workspace`
- `wait` and `timeout_seconds`

### Automation mode

The `automation` builtin runs roadmap-oriented automation and launches
autonomous teams for phases. It is the higher-level path for resumable,
planning-driven execution.

### Status and deletion

- `team_list` returns all persisted teams with aggregate status.
- `team_get` returns one team with per-lane metadata and conversation preview.
- `team_orchestrate` starts or retries the built-in coordinator for an existing
  team.
- `team_cleanup` removes managed git worktrees and branches without deleting
  the team record.
- `team_delete` cancels active lanes, stops orchestration, removes the team
  manifest, and attempts to clean up managed git worktrees and branches.

Deleting a team does not delete agent manifests by default, so lane audit data
remains available. Pass `delete_agent_files: true` to `team_delete` or
`team_cleanup` when lane output, manifest, session, and conversation files
should be removed too.

## Lifecycle

1. A caller invokes `team_create`, `autonomous`, or `automation`.
2. The runtime turns each lane into a `tools.AgentInput`.
3. Routing metadata is resolved from lane fields and model routing config.
4. `tools.ExecuteAgent` writes an agent Markdown handoff and JSON manifest.
5. The lane runner starts in a goroutine.
6. The team registry persists a team manifest with task IDs and agent IDs.
7. A team orchestrator waits for lane terminal states. If a required lane fails,
   it records task coverage and launches a backup agent for that failed task.
8. Once required work is covered by original or backup lanes, the orchestrator
   applies each lane's `merge_policy`, coordinates managed worktree integration,
   runs post-merge verification only when at least one branch was merged, and writes
   `~/.tastecode/teams/<team-id>-orchestration.md`.
9. `team_get`, `team_list`, `/api/workforce`, and UI streams derive status from
   agent manifests.
10. `team_orchestrate` can retry coordination after a failed or skipped
   orchestration.
11. `team_cleanup` or `team_delete` removes managed worktrees; `team_delete`
    also cancels active lanes and removes the team record.

Team status is derived from lane status:

- any failed required work means the team is `failed`,
- a failed original lane can still complete if a backup agent covers that task
  and final verification passes,
- all completed lanes means `completed` after active orchestration is terminal,
- any active lane means `running`,
- active orchestration keeps the team `running`,
- missing or unknown-only lane data is treated as a failure state.

## Workspace Isolation

Each lane can run in the shared workspace or an isolated git worktree.

When `isolate_workspace` is true, the runtime tries to create:

```text
~/.tastecode/worktrees/<agent-id>
```

with a branch named:

```text
tastecode/agent-<agent-id>
```

Isolation falls back to the provided or shared workspace when:

- the source directory is not a git repository,
- `git worktree add` fails,
- the worktree parent cannot be created,
- `TASTECODE_AGENT_WORKTREE=off` is set.

Fallbacks are recorded in the agent manifest as `workspace_note`.

## Settings

Workspace settings live in:

```text
.tastecode/settings.json
```

The Team Agent settings section is:

```json
{
  "teamAgent": {
    "laneCount": 3,
    "isolateWorkspace": true,
    "privacy": "allow_cloud",
    "timeoutSeconds": 600,
    "defaultProvider": "",
    "defaultModel": "",
    "defaultBaseURL": "",
    "defaultResponsibility": "",
    "defaultComplexity": "",
    "postMergeCommands": []
  }
}
```

The Go config layer validates and persists these fields, and the Flutter
Settings tab exposes them as structured controls. The current launch tools still
accept explicit lane fields; when a launch path does not consume a stored
default yet, pass the equivalent field directly in the tool input.

Validation rules include:

- `laneCount`: 1 to 20,
- `timeoutSeconds`: 1 to 86400,
- `privacy`: `local_only`, `allow_cloud`, or `cloud_preferred`,
- `defaultBaseURL`: empty or URL-shaped.
- `postMergeCommands`: non-empty shell command strings run after managed
  worktree merges. Multiple commands are joined with `&&`; when absent, the
  orchestrator falls back to conservative discovery such as `go test ./...` or
  package-manager `test` scripts.

`performance.agentLaneParallelism` is also relevant: autonomous mode uses the
detected agent lane parallelism when `lane_count` is omitted.

## Status in the UI

The runtime exposes workforce state through:

- terminal/TUI workforce events,
- `GET /api/workforce?workspaceRoot=<path>`,
- `GET /api/workforce/events?workspaceRoot=<path>` server-sent events,
- Flutter `RuntimeWorkforce` models and `_WorkforceProgressBlock`.

The UI shows team progress, lane names, active/failed/done counts, provider and
workspace metadata where available, and recent conversation preview lines when
they exist.

## Important Files

| File | Role |
| --- | --- |
| `go/internal/runtime/mvp_tool_specs.go` | Tool schemas for team, autonomous, and automation builtins. |
| `go/internal/runtime/handler_builtins.go` | Team create/list/get/delete/orchestrate/cleanup handlers and roadmap-derived lane creation. |
| `go/internal/runtime/autonomous.go` | Autonomous cowork mode and default lane templates. |
| `go/internal/runtime/automation.go` | Roadmap-driven automation that launches autonomous teams. |
| `go/internal/runtime/team_cron_registry.go` | Team data model, lifecycle enum, persistence registry. |
| `go/internal/runtime/team_status.go` | Team status aggregation and conversation preview loading. |
| `go/internal/runtime/team_cleanup.go` | Managed worktree cleanup during team deletion. |
| `go/internal/runtime/agent_routing.go` | Per-lane model/provider route resolution. |
| `go/internal/tools/agent.go` | Agent lane input/output, manifest persistence, workspace isolation, runner hook. |
| `go/internal/webui/server.go` | Workforce HTTP and SSE endpoints for Flutter clients. |
| `go/internal/tui/workforce.go` | Terminal workforce event normalization and rendering. |
| `go/internal/config/workspace_settings.go` | Team Agent settings DTOs, validation, redaction, and persistence. |
| `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` | Flutter Team Agent settings and workforce models. |
| `clients/flutter/tastecode_ui/lib/src/components/conversation_workforce.dart` | Flutter workforce progress block. |

## Troubleshooting

If a team appears but no lane work happens, inspect the lane manifest
`current_activity`, `derived_state`, and recent conversation preview. The
Go-backed runtime runner should write nested conversation activity as it runs.

If a lane is missing from a team, inspect `warnings` in the `team_create`
response. Common causes are an unknown `task_id` or a failed agent launch.

If worktree isolation did not happen, inspect the lane manifest fields
`workspace_mode`, `workspace_managed`, and `workspace_note`. The usual causes
are non-git workspaces, git worktree errors, or `TASTECODE_AGENT_WORKTREE=off`.

If the UI does not show workforce state, verify that `team_list` returns teams
for the workspace and that `/api/workforce?workspaceRoot=<path>` returns a
non-empty payload.

If model routing picks the wrong provider, pass explicit `provider`, `model`,
or `base_url` on the lane, or preview routing with `model_route_preview` using
the same responsibility, privacy, and capability hints.

## Extension Points

The Go runtime extension points are now:

1. `AgentJobRunner` for lane execution, cancellation, session persistence, and
   per-lane summaries.
2. `team_orchestrate` for retrying the parent coordinator after manual conflict
   or verification fixes.
3. `teamAgent.postMergeCommands` for workspace-specific verification.
4. `team_cleanup` and `team_delete.delete_agent_files` for explicit artifact
   retention or removal.

These keep the team registry, manifests, routing, worktree isolation, and UI
status surfaces stable while allowing execution and verification behavior to
evolve.
