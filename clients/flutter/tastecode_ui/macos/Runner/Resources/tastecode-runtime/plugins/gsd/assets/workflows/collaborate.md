<purpose>
Coordinate concurrent GSD development by humans, agents, or CI-backed workers on the same GitHub repository. The workflow prevents conflicts by making ownership, branch base, sync status, and PR readiness explicit before work starts or merges.
</purpose>

<required_reading>
Read these references before taking action:

@~/.claude/get-shit-done/references/multi-developer-github.md
@~/.claude/get-shit-done/references/workstream-flag.md
@~/.claude/get-shit-done/references/git-integration.md
</required_reading>

<process>

## 1. Parse Mode

Parse `$ARGUMENTS`:

```text
MODE = first token, one of setup/status/sync/pr/review
WORKSTREAM = second token or active GSD workstream
```

If no mode is supplied, use `status`.

Never assume GitHub is available. If `gh` is missing or unauthenticated, still complete local checks and print the GitHub commands the developer should run.

## 2. Inspect Repository State

Run read-only checks first:

```bash
git rev-parse --show-toplevel
git remote -v
git branch --show-current
git status --short
git fetch --all --prune
git branch -vv
```

If not a git repository, stop and ask whether to initialize git. Do not initialize automatically in an existing non-git project with unknown ownership.

Identify the base branch:
1. `origin/main` if it exists
2. `origin/master` if it exists
3. the branch configured in `.planning/collaboration/OWNERSHIP.md`
4. ask the user

## 3. Load Collaboration State

Read if present:

```text
.planning/collaboration/OWNERSHIP.md
.planning/workstreams/*/SYNC.md
.planning/workstreams/*/CONFLICTS.md
.planning/ROADMAP.md
.planning/STATE.md
```

If ownership docs do not exist and mode is `status`, report that collaboration is not initialized and suggest `setup`.

## 4. Setup Mode

When `MODE=setup`:

1. Create `.planning/collaboration/OWNERSHIP.md` if missing.
2. Create `.planning/workstreams/<workstream>/SYNC.md` and `CONFLICTS.md` if a workstream is known.
3. Ask for or infer:
   - workstream name
   - owner name or role
   - branch name
   - owned paths
   - shared files
   - integration owner
4. Refuse overlapping ownership unless the user confirms one branch is the integration owner for the overlap.

Suggested branch format:

```text
gsd/<workstream>/<owner>/<short-objective>
```

Show the safe branch command but do not run it if the working tree is dirty:

```bash
git checkout -b "gsd/<workstream>/<owner>/<short-objective>" <base-branch>
```

## 5. Status Mode

When `MODE=status`:

Report:
- current branch and base branch
- dirty working tree files
- active ownership rows
- owned-path overlaps
- shared files with no owner
- branches ahead/behind base
- open PR state if `gh` is available

Use:

```bash
git for-each-ref --format='%(refname:short) %(upstream:short) %(ahead-behind:upstream)' refs/heads
git diff --name-only <base>...HEAD
gh pr list --state open --json number,title,headRefName,baseRefName,mergeStateStatus,isDraft 2>/dev/null || true
```

If a branch touches files outside its ownership, mark it as blocked until ownership is updated or the files are removed from the branch.

## 6. Sync Mode

When `MODE=sync`:

Preconditions:
- working tree must be clean, or the developer must explicitly choose stash/commit/abort
- current branch must not be the protected base branch
- ownership must cover intended files

Run or present:

```bash
git fetch origin
git rebase <base-branch>
git diff --check
git diff --name-only <base-branch>...HEAD
```

If conflicts occur:
- stop automatic work
- record conflicted files in `.planning/workstreams/<workstream>/CONFLICTS.md`
- map each conflicted file to its ownership row
- ask the integration owner before resolving shared files

Do not continue implementation while the branch is conflicted.

## 7. PR Mode

When `MODE=pr`:

Create or update `.planning/workstreams/<workstream>/PR.md` with:

```markdown
# PR: <workstream objective>

Workstream:
Owner:
Branch:
Base:
Owned paths:
Shared files touched:
Tests:
Conflict notes:
GSD artifacts:
```

Run read-only checks:

```bash
git diff --name-only <base>...HEAD
git diff --check
```

If `gh` is available, inspect:

```bash
gh pr view --json mergeStateStatus,reviewDecision,statusCheckRollup 2>/dev/null || true
```

Show the draft PR command:

```bash
git push -u origin HEAD
gh pr create --draft --base <base-name> --head "$(git branch --show-current)" --body-file ".planning/workstreams/<workstream>/PR.md"
```

Do not mark a PR ready if it has GitHub conflicts, failing required checks, ownership overlap, or unresolved shared-file decisions.

## 8. Review Mode

When `MODE=review`, act as integration owner:

1. list open PRs
2. group by owned paths and shared files
3. recommend merge order
4. identify PRs that must rebase
5. identify shared files requiring manual review

Recommended merge order:
1. schema/dependency/config PRs that unblock others
2. isolated leaf workstreams
3. broad refactors
4. integration cleanup

After each merge, tell active developers to rebase before continuing.

## 9. Output

Always finish with:
- current collaboration status
- blocked branches or files
- exact next command for each developer
- whether it is safe to continue coding

</process>
