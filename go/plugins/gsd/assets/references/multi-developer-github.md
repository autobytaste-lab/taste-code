# Multi-Developer GitHub Coordination

## Purpose

Allow multiple developers, agents, or terminals to build the same repository at the same time without corrupting the working tree, overwriting `.planning` state, or creating avoidable GitHub merge conflicts.

## Core Invariants

1. One workstream per independent objective.
2. One branch per human developer or autonomous lane.
3. One explicit write ownership set per branch.
4. One integration owner merges PRs into the shared base.
5. No direct pushes to `main`, `master`, release branches, or another developer's branch.
6. Shared files need a named owner for the current interval.

Shared files include:
- dependency locks: `package-lock.json`, `pnpm-lock.yaml`, `yarn.lock`, `go.sum`, `Cargo.lock`, `poetry.lock`
- generated registries, route tables, migrations, protobuf/openapi outputs, and schema files
- project-wide config such as CI, lint, formatting, Docker, deployment, and auth config
- `.planning/STATE.md`, `.planning/ROADMAP.md`, `.planning/PROJECT.md`, `.planning/REQUIREMENTS.md`

## Branch Model

Use branch names that encode ownership and intent:

```text
gsd/<workstream>/<owner>/<short-objective>
```

Examples:

```text
gsd/auth/alice/session-refresh
gsd/billing/bob/webhook-retry
gsd/kg/agent-qa/semantic-search-tests
```

Before starting work:

```bash
git fetch --all --prune
git status --short
git branch --show-current
git checkout -b "gsd/<workstream>/<owner>/<short-objective>" origin/main
```

If the repo uses a release or develop branch, replace `origin/main` with the agreed base.

## Ownership Manifest

Every concurrent workstream should create or update:

```text
.planning/collaboration/OWNERSHIP.md
```

Use this format:

```markdown
# Collaboration Ownership

Base branch: origin/main
Integration owner: <name-or-role>
Updated: <timestamp>

| Workstream | Owner | Branch | Owned paths | Shared files | Status |
| --- | --- | --- | --- | --- | --- |
| auth | Alice | gsd/auth/alice/session-refresh | internal/auth/**, web/auth/** | go.sum | active |
| billing | Bob | gsd/billing/bob/webhook-retry | internal/billing/** | none | active |

## Rules

- Developers may edit only owned paths unless they first update this manifest.
- Shared files require coordination in chat or PR comments before editing.
- If ownership overlaps, split the work or serialize the PRs.
```

Each workstream may also keep local notes under:

```text
.planning/workstreams/<workstream>/SYNC.md
.planning/workstreams/<workstream>/CONFLICTS.md
```

## Pre-Work Conflict Gate

Before any edit, run:

```bash
git fetch --all --prune
git status --short
git diff --name-only origin/main...HEAD
```

Block and ask for coordination if:
- the working tree has uncommitted changes from another person
- the intended files overlap with another active ownership row
- the branch is based on an old base and the target files changed on the base branch
- the task requires a shared file without an owner

## During Work

Keep commits small and scoped to ownership:

```bash
git diff --name-only
git add <owned-files>
git commit -m "feat(<workstream>): <specific outcome>"
```

Do not include unrelated `.planning` phase artifacts in product PRs unless they are structural planning files required for coordination.

If a developer needs to edit outside their owned paths:
1. stop edits
2. update `OWNERSHIP.md`
3. notify the integration owner
4. sync with the base branch before continuing

## Pre-Push Gate

Before pushing:

```bash
git fetch origin
git rebase origin/main
git diff --check
git status --short
git diff --name-only origin/main...HEAD
```

Then run the relevant tests for the owned scope. For example:

```bash
go test ./internal/auth ./cmd/server
npm test -- --runInBand auth
```

If rebase reports conflicts:
- do not guess through unrelated conflicts
- preserve the other developer's intent
- update `.planning/workstreams/<workstream>/CONFLICTS.md`
- ask the integration owner when the correct resolution is a product or architecture choice

## Pull Request Gate

Open draft PRs early so GitHub can detect conflicts:

```bash
git push -u origin HEAD
gh pr create --draft --base main --head "$(git branch --show-current)" \
  --title "<workstream>: <objective>" \
  --body-file .planning/workstreams/<workstream>/PR.md
```

PR body should include:
- GSD workstream
- owner
- owned paths
- shared files touched
- tests run
- known conflicts or coordination notes
- follow-up phases if any

Before marking ready:

```bash
gh pr view --json mergeStateStatus,reviewDecision,statusCheckRollup
gh pr diff --name-only
```

Do not mark ready if GitHub reports conflicts, required checks fail, or ownership overlaps are unresolved.

## Integration Owner Rules

The integration owner merges in this order:
1. dependency or schema PRs that other PRs depend on
2. isolated leaf workstreams
3. broad refactors
4. final integration and cleanup

After each merge:

```bash
git fetch origin
git checkout main
git pull --ff-only
```

Then notify active workstreams to rebase before continuing.

## Conflict Recovery

When a conflict appears:
1. Identify files with `git status --short`.
2. Check ownership rows for every conflicted file.
3. For files owned by another branch, prefer their already-merged intent unless the current PR has newer explicit requirements.
4. For shared files, resolve only after confirming the owner or integration rule.
5. Re-run tests covering both sides.
6. Record the resolution in `CONFLICTS.md` and the PR.

Never resolve conflicts by deleting another developer's work unless the integration owner explicitly approves it and the deletion is documented.
