---
name: gsd:collaborate
description: Coordinate multiple developers or agents on GitHub without branch, PR, or file ownership conflicts
argument-hint: "[setup|status|sync|pr] [workstream]"
allowed-tools:
  - Read
  - Write
  - Bash
  - Glob
  - Grep
  - AskUserQuestion
---
<objective>
Prepare or inspect a multi-developer GSD collaboration setup for the current repository.

Use workstreams, explicit file ownership, isolated Git branches, draft PRs, and pre-push sync gates so multiple developers can contribute at the same time without conflicting with the GitHub codebase.

**Creates/Updates when needed:**
- `.planning/collaboration/OWNERSHIP.md`
- `.planning/workstreams/<name>/SYNC.md`
- `.planning/workstreams/<name>/CONFLICTS.md`
- `.planning/workstreams/<name>/PR.md`
</objective>

<execution_context>
@~/.claude/get-shit-done/workflows/collaborate.md
@~/.claude/get-shit-done/references/multi-developer-github.md
@~/.claude/get-shit-done/references/workstream-flag.md
@~/.claude/get-shit-done/references/git-integration.md
</execution_context>

<context>
Modes:
- `setup [workstream]` — create/update collaboration ownership docs and branch guidance
- `status` — inspect active branches, ownership, and PR conflict risk
- `sync [workstream]` — fetch/rebase/check owned paths before continuing work
- `pr [workstream]` — prepare draft PR body and pre-ready checklist

If no mode is supplied, default to `status`.
</context>

<process>
Execute the collaboration workflow from @~/.claude/get-shit-done/workflows/collaborate.md end-to-end.
Do not push, rebase, or alter branches without showing the intended command and confirming it is safe for the current repository state.
</process>
