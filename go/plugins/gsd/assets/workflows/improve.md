<purpose>
Run an autonomous improvement loop for the current project: discover ideas, choose one objective, build it, verify it, and record evidence. This is for improving an existing project, not creating a fresh project plan.
</purpose>

<required_reading>
Read the invoking prompt's GSD improvement state first. Then read only the most relevant planning files and code paths needed to choose and implement the improvement.

Prefer knowledge graph context when available before broad file reads.

If other developers, agents, or GitHub PRs are active, follow
`references/multi-developer-github.md`: select an improvement that has clear file
ownership, avoid shared-file edits unless coordinated, and prepare draft PR notes
under the active workstream before broad implementation.
</required_reading>

<available_agent_types>
Use these GSD roles when the task is complex enough to benefit from delegation:
- gsd-project-researcher — extracts current project behavior, planning state, and codebase facts
- gsd-business-analyst — evaluates user value, priority, success criteria, and risk
- gsd-system-engineer — evaluates runtime, integration, reliability, performance, and operational constraints
- gsd-software-architect — evaluates architecture fit, tech stack, boundaries, and maintainability
- gsd-roadmapper — turns oversized improvements into roadmap phases
- gsd-executor — implements the selected improvement
- gsd-qa-engineer — verifies behavior, tests, edge cases, and user flow quality
- gsd-code-reviewer — reviews implementation quality, regressions, maintainability, and missing tests
- gsd-verifier — checks that the selected objective is actually satisfied
</available_agent_types>

<process>

## 1. Initialize

Use the improvement directory from the GSD output. If it is missing, create `.planning/improvements/<timestamp>-improve-current-project`.

Create or update `IMPROVEMENT.md` only as a session index. Keep detailed artifacts in:

```text
IDEAS.md
OBJECTIVE.md
PLAN.md
EXECUTION.md
QA.md
REVIEW.md
SUMMARY.md
```

Run knowledge graph preflight when tools are available:

```text
knowledge_graph_status
knowledge_graph_update when the graph or embeddings are stale/missing and allowed
knowledge_graph_architecture for architecture-level context
knowledge_graph_related_context for likely improvement areas
```

If knowledge graph tools are unavailable, use targeted `rg`, file reads, git status, and project manifest inspection.

## 2. Discover Candidate Improvements

Gather evidence from the project, not from a fixed checklist:
- current `.planning` documents and roadmap status
- README and run/test commands
- package manifests and architecture boundaries
- recent git changes if available
- obvious bugs, missing verification, UX gaps, performance waste, provider/runtime issues, or maintainability risks

Generate 3-5 candidate improvements in `IDEAS.md`.

For each candidate, record:
- evidence from files, docs, commands, or observed behavior
- user or developer value
- implementation effort
- regression risk
- verification path
- whether it should be done now or converted into a roadmap phase

## 3. Choose Objective

Select exactly one improvement for this run unless the user gave a specific objective that is already concrete and feasible.

Use this priority order:
1. Fix a confirmed blocker or broken core workflow.
2. Improve reliability, provider/runtime behavior, or verification quality.
3. Reduce user friction in an active workflow.
4. Improve maintainability where it unlocks future work.

Ask the user one focused question only when the decision is irreversible or depends on missing external product information.

Write `OBJECTIVE.md` with:
- selected objective
- why it wins over other candidates
- files or modules likely affected
- acceptance checks
- explicit non-goals

## 4. Plan Small

Write `PLAN.md` as a short, executable checklist. Keep changes scoped.

If the objective is too large for one session, update or append a `ROADMAP.md` phase instead and stop implementation after recording the new phase and rationale.

When concurrent contributors are active, add a `GitHub Coordination` section to
`PLAN.md` with:
- workstream name
- branch name
- owned paths
- shared files touched
- required rebase/check commands
- PR readiness checks

## 5. Build

Implement in small steps.

Record in `EXECUTION.md`:
- files changed
- key decisions
- commands run
- tool or agent work performed
- any blockers or scope reductions

Use concurrent agents only for independent work with disjoint ownership. Do not delegate urgent blocking work when the next local step depends on it.

## 6. QA And Review

Run targeted verification first, then broader checks when risk justifies it.

Write `QA.md` with:
- commands run
- expected result
- actual result
- failures and fixes
- unverified areas

Write `REVIEW.md` with:
- code review findings and resolutions
- regression risks
- missing tests or reasons tests were not added
- satisfied, blocked, or unverified status for each acceptance check

Do not claim there are no bugs. Say what was checked and what remains outside scope.

## 7. Finalize

Write `SUMMARY.md` with:
- chosen idea
- implemented changes
- verification evidence
- residual risks
- follow-up roadmap phase or task if needed

</process>
