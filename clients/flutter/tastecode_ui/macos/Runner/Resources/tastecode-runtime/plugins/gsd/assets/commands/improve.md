---
name: gsd:improve
description: Autonomously discover and build the next best improvement for the current project
argument-hint: "[objective]"
allowed-tools:
  - Read
  - Write
  - Bash
  - Glob
  - Grep
  - AskUserQuestion
  - Task
  - Agent
---
<objective>
Discover the highest-value improvement for the current project, choose one objective with evidence, implement it in small verified steps, then record QA and review evidence.

**Creates/Updates:**
- `.planning/improvements/<run>/IDEAS.md` — candidate improvements and scoring
- `.planning/improvements/<run>/OBJECTIVE.md` — selected objective and rationale
- `.planning/improvements/<run>/PLAN.md` — implementation plan
- `.planning/improvements/<run>/EXECUTION.md` — work log and files changed
- `.planning/improvements/<run>/QA.md` — verification evidence
- `.planning/improvements/<run>/REVIEW.md` — code review evidence
- `.planning/improvements/<run>/SUMMARY.md` — final outcome and follow-up
</objective>

<execution_context>
@~/.claude/get-shit-done/workflows/improve.md
@~/.claude/get-shit-done/references/agent-contracts.md
@~/.claude/get-shit-done/references/context-budget.md
@~/.claude/get-shit-done/references/gates.md
@~/.claude/get-shit-done/references/multi-developer-github.md
</execution_context>

<process>
Execute the improvement workflow from @~/.claude/get-shit-done/workflows/improve.md end-to-end.
Use the user's argument only as an objective seed. If it is broad or missing, infer candidate improvements from the current workspace before selecting one.
</process>
