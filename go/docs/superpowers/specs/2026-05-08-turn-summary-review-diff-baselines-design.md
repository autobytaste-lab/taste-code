# Turn Summary and Review Diff Baseline Design

## Summary

TasteCode currently risks showing incomplete change information when AutoByTaste or task automation commits after each task. A post-turn summary can miss total file changes because the working tree may be clean by the time the summary renders. The right-sidebar Review panel can also show an empty or partial diff if it relies on uncommitted changes or the most recent commit boundary instead of the branch's baseline.

Fix this by treating Review diff and Turn summary diff as separate concepts:

- Right-sidebar Review shows the full branch/project diff against the default branch baseline.
- Turn summary shows changes made during exactly one assistant turn, even if those changes were committed before the turn finished.

## Problem

The existing turn summary renderer infers changed files mostly from write-like tool calls. That misses changes made through shell commands, formatters, generators, git commits, or any tool that does not expose a file path in a standard input field. When AutoByTaste commits after a task, the working tree may be clean, so a summary based on uncommitted status cannot show the files changed by that turn.

The Review panel has a different purpose. It should answer, "What changed on this branch compared with the default branch?" It should not be limited to the current working tree or to changes after the most recent automated commit.

## Goals

- Make right-sidebar Review show total branch changes against the default branch baseline.
- Make Turn summary show files changed during one assistant turn by comparing git state at turn start and turn end.
- Include commits created during a turn in that turn's summary.
- Include staged, unstaged, and untracked changes that remain at turn end.
- Keep AutoByTaste/task commits visible in Review because they are part of the branch diff.
- Degrade gracefully when git is unavailable or a baseline cannot be resolved.
- Preserve the current visual style unless the existing UI needs a clear baseline warning.

## Non-goals

- Redesigning the right-sidebar Review UI.
- Redesigning the Turn summary card.
- Changing AutoByTaste workflow milestones, approvals, or commit policy.
- Preventing AutoByTaste or task automation from committing completed work.
- Building a complete pull-request review system.
- Replacing existing tool-count rendering in Turn summary.

## Existing context

`internal/tui/turn_summary.go` renders the post-turn summary. It currently counts tools and extracts changed paths from write-like tool-use inputs. This is useful as a fallback, but it is not authoritative for git changes.

The Go codebase already has git-related helpers in packages such as `internal/git` and runtime git workflow code. Existing helpers can run git commands, inspect status, and compute basic diffs, but this design needs an explicit distinction between per-turn diffs and branch review diffs.

The recent AutoByTaste work added project-scoped workflow state and a AutoByTaste right-sidebar tab. Because AutoByTaste can produce design/spec commits during a workflow, diff logic must not assume that a clean working tree means no work happened.

## Proposed design

Add a small reusable git diff summary layer and use it from two separate paths: `TurnDiffSummary` and `ReviewDiffSummary`.

### Git diff summary helper

Create or extend a focused helper that can answer:

- current `HEAD` hash with `git rev-parse HEAD`
- default branch candidate
- merge-base between the default branch and `HEAD`
- changed files between two refs
- changed files between a ref and the working tree/index
- untracked files

Normalize git output into a simple changed-file record:

```text
path, status
```

The status should preserve enough information for display and tests, such as added, modified, deleted, renamed, copied, type-changed, and untracked. Rename output should count the resulting file once while retaining the old path if useful for future UI details.

The helper should not own UI rendering. It should return structured data plus baseline metadata and any non-fatal warning.

### TurnDiffSummary

Turn summary measures one assistant turn. It should not reuse the Review baseline.

At turn start, capture:

```text
turnStartRef = git rev-parse HEAD
```

After model output, tool calls, and any AutoByTaste/task commits complete, capture:

```text
turnEndRef = git rev-parse HEAD
```

Then compute committed changes during the turn:

```text
git diff --name-status turnStartRef turnEndRef
```

Also include changes that remain staged or unstaged at turn end:

```text
git diff --name-status turnEndRef
git diff --name-status --cached turnEndRef
```

Include untracked files in the turn scope if they exist at turn end and were created during the turn. If exact creation timing is not cheaply available, it is acceptable for the first implementation to include current untracked files in the turn summary, because untracked files are user-visible pending changes and should not be hidden.

Merge and dedupe changed-file records by path. If the same file appears in a commit and is later modified in the working tree, count it once.

`RenderTurnSummary` should receive or derive the git-based changed-file list when available. It can keep using tool-use extraction as a fallback when git snapshot or diff computation fails. Tool counts should continue to come from assistant tool-use blocks.

### ReviewDiffSummary

Review measures the branch/project against the default branch. It should not use the turn start ref.

Resolve the default branch using this fallback order:

1. configured or upstream default branch if available
2. `origin/HEAD`
3. `origin/main`
4. `origin/master`
5. local `main`
6. local `master`

Compute the review baseline with:

```text
git merge-base defaultBranch HEAD
```

Then compute the branch diff from that baseline to current branch state. The Review panel should include committed branch changes plus staged, unstaged, and untracked working tree changes. This makes the panel show all changes that would be reviewed for the branch, including AutoByTaste spec commits and task commits.

If the default branch cannot be resolved, Review should stay usable. It should fall back to current working tree/index changes and expose a clear warning such as:

```text
Review baseline unavailable; showing working tree changes only.
```

A failed baseline must not be presented as a true empty diff.

## Data flow

### Turn summary flow

```text
assistant turn starts
  -> capture HEAD as turnStartRef
assistant/model/tools run
AutoByTaste/task automation may commit
assistant turn completes
  -> capture HEAD as turnEndRef
  -> diff turnStartRef..turnEndRef
  -> include staged and unstaged changes from turnEndRef
  -> include relevant untracked files
  -> merge/dedupe changed files
  -> render Turn summary
```

### Review panel flow

```text
Review panel opens or refreshes
  -> resolve default branch
  -> compute merge-base(defaultBranch, HEAD)
  -> diff baseline..HEAD
  -> include staged, unstaged, and untracked working tree changes
  -> render total branch/project changes
```

## Error handling

Git failures should not interrupt chat, AutoByTaste workflows, commits, or UI rendering.

For Turn summary:

- If capturing `turnStartRef` fails, continue the turn and use tool-based changed-file fallback.
- If capturing `turnEndRef` fails, render the summary without git-derived changes or use the fallback.
- If `git diff turnStartRef turnEndRef` fails, log/debug the error and use fallback extraction.
- If git-derived diff succeeds and is empty, showing `No file edits` is correct.

For Review:

- If the repo is not a git repo, show no git review diff and avoid crashing.
- If default branch resolution fails, show a baseline warning and working tree changes only.
- If merge-base fails, show a baseline warning and working tree changes only.
- If the baseline succeeds and the diff is empty, showing no changed files is correct.
- If the baseline fails, do not show an empty state that implies the branch has no changes.

## Edge cases

- **AutoByTaste commits during a turn:** included by `turnStartRef..turnEndRef`.
- **Multiple commits during a turn:** included as one combined turn diff.
- **No commit during a turn:** staged, unstaged, and untracked changes at turn end are still included.
- **File changed in commit and again after commit:** counted once in the turn summary.
- **Renames:** counted once, preferably using the new path for compact display.
- **Deleted files:** counted and displayed as changed files.
- **Default branch missing locally:** fallback through remote and local branch candidates.
- **Detached HEAD:** Turn summary can still use hashes; Review may need a baseline warning if no default branch can be resolved.
- **Initial commit or unborn branch:** fall back gracefully because merge-base or rev-parse may fail.
- **Subdirectories/workspaces:** git commands should run at the repository root when known, while displayed paths should remain useful to the current workspace.

## Testing plan

Add helper tests using temporary git repositories:

- Turn summary includes files committed during one turn.
- Turn summary includes multiple commits created during one turn.
- Turn summary includes unstaged changes left after `turnEndRef`.
- Turn summary includes staged changes left after `turnEndRef`.
- Turn summary includes untracked files at turn end.
- Turn summary dedupes a file changed in a commit and then changed again in the working tree.
- Review diff shows branch changes across multiple commits after branching from the default branch.
- Review diff includes AutoByTaste/spec commits because they are branch changes.
- Default branch fallback order works for `origin/HEAD`, `origin/main`, `origin/master`, `main`, and `master`.
- Missing git repository degrades without panic.
- Invalid refs or failed merge-base degrade without panic.
- Empty successful diff is distinguishable from failed baseline.

Add or update Turn summary renderer tests so the renderer can display an injected git-derived changed-file list while keeping existing tool-count behavior.

Add integration-style coverage around the assistant submit/turn path so a committed edit still appears in the rendered Turn summary.

## Acceptance criteria

- After a turn that commits file changes, the Turn summary shows the correct changed-file count instead of `No file edits`.
- After AutoByTaste commits task/spec changes, the right-sidebar Review still shows total branch changes against the default branch.
- Review does not silently show an empty diff when default branch baseline resolution fails.
- Existing Turn summary tool-count rendering continues to work.
- Git failures degrade gracefully without interrupting the conversation or workflow.
