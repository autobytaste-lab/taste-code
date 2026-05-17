# Multi-Agent Autonomous Workflow

The TasteCode Go runtime provides a sophisticated multi-agent orchestration system that allows for parallelizing complex software engineering tasks across specialized "lanes." This is primarily exposed through the `autonomous` command and underpinned by the `team` management primitives.

## 1. High-Level: The `autonomous` Flow

The `/autonomous` flow is designed to take a high-level objective (e.g., *"Migrate the authentication logic from JWT to OAuth2"*) and automatically decompose it into a team of specialized agents.

### How it Works
When an autonomous session is started:
1. **Objective Analysis**: The system takes the user's objective.
2. **Lane Generation**: It generates a set of "Lanes." A lane is essentially a sub-agent with a specific responsibility and a tailored prompt.
3. **Team Launch**: It invokes the `team_create` primitive to spawn these agents in parallel.
4. **Isolation**: By default, each agent operates in an isolated workspace to prevent conflicting edits during the initial phase of work.

### Default Specializations (Lanes)
If no specific lanes are provided, the system defaults to a 5-agent team:

| Lane | Responsibility | Subagent Type |
| :--- | :--- | :--- |
| **Explore** | Map codebase, identify files, risks, and entry points. | `Explore` |
| **Implement** | Implement changes in relevant files; keep edits scoped. | `general-purpose` |
| **Verify** | Run validation, inspect failures, report remaining risks. | `verification` |
| **Docs** | Update documentation and migration status. | `general-purpose` |
| **Review** | Review final changes for regressions and integration issues. | `verification` |

### The Coordination Contract
To prevent agents from stepping on each other's toes, every autonomous agent is given a **Coordination Contract**:
* **Scoped Work**: Work only on your assigned lane responsibility.
* **No Undo**: Do not undo changes made by other lanes.
* **Concrete Output**: Prefer direct code edits and concrete verification.
* **Clear Handoffs**: If a concern belongs to another lane, note the handoff clearly instead of expanding scope.

---

## 2. Low-Level: Team Primitives

The `autonomous` flow is a wrapper around the `team` management system. You can manually control teams using these primitives:

### Team Creation (`team_create`)
Teams are created by defining a list of tasks. Each task can be mapped to an agent with specific configurations:
* **Model/Provider**: Different lanes can use different LLMs (e.g., a stronger model for Review, a faster one for Explore).
* **Workspace Isolation**: Control whether agents share the same directory or get isolated worktrees.
* **Custom Prompts**: Define exactly what each agent in the team should focus on.

### Team Monitoring (`team_get` / `autonomous status`)
Since teams run asynchronously in the background, monitoring is handled via:
- **Status Checks**: Tracking if a team is `Created`, `Running`, `Completed`, or `Failed`.
- **Lane Inspection**: Aggregating the state of individual agent lanes to see who is blocked and who has finished.
- **Coordination Inspection**: Reporting the built-in orchestrator state after lanes finish, including managed worktree merges, post-merge verification, and the final team synthesis report.

### Team Lifecycle
1. **Spawn**: Agents are launched as separate processes (sub-agents).
2. **Execution**: Agents use their toolsets to modify the codebase and verify results.
3. **Aggregation**: The system tracks the output files and manifests produced by each lane.
4. **Coordination**: The parent team orchestrator waits for lane completion, merges managed worktree branches when safe, runs configured or discovered post-merge verification, and writes a synthesis report.
5. **Retry**: `team_orchestrate` can restart coordination for an existing team after manual conflict or verification fixes.
6. **Cleanup**: Managed worktrees can be cleaned up via `team_cleanup` or `team_delete`; both can remove lane files when `delete_agent_files` is requested.

---

## 3. Technical Architecture Summary

```mermaid
graph TD
    User[User Objective] --> Auto[Autonomous Orchestrator]
    Auto --> LaneGen[Lane Generator]
    LaneGen --> TeamCreate[Team Create Primitive]
    TeamCreate --> Agent1[Explore Agent]
    TeamCreate --> Agent2[Implement Agent]
    TeamCreate --> Agent3[Verify Agent]
    Agent1 --> Workspace1[Isolated Worktree A]
    Agent2 --> Workspace2[Isolated Worktree B]
    Agent3 --> Workspace3[Isolated Worktree C]
    Workspace1 & Workspace2 & Workspace3 --> TeamStatus[Team Status Aggregator]
    TeamStatus --> UserResult[Final Result/Report]
```

## 4. Key Configuration Options

When launching multi-agent work, the following parameters can be tuned:
- `lane_count`: Number of agents to spawn (default 3, max 5).
- `isolate_workspace`: Boolean. When true, each agent gets a clean git worktree.
- `wait`: Boolean. If true, the calling process will block until the team completes or times out.
- `timeout_seconds`: Maximum duration for the team to complete its objective before being marked as timed out.
