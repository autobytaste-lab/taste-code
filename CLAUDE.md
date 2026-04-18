# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Detected stack
- Languages: Rust.
- Frameworks: none detected from the supported starter markers.

## Verification
- Run Rust verification from `rust/`: `cargo fmt`, `cargo clippy --workspace --all-targets -- -D warnings`, `cargo test --workspace`
- `src/` and `tests/` are both present; update both surfaces together when behavior changes.

## Repository shape
- `rust/` contains the Rust workspace and active CLI/runtime implementation.
- `src/` contains source files that should stay consistent with generated guidance and tests.
- `tests/` contains validation surfaces that should be reviewed alongside code changes.

## Working agreement
- Prefer small, reviewable changes and keep generated bootstrap files aligned with actual repo workflows.
- Keep shared defaults in `.claude.json`; reserve `.claude/settings.local.json` for machine-local overrides.
- Do not overwrite existing `CLAUDE.md` content automatically; update it intentionally when repo workflows change.

## Non-Negotiable Rules

1. **Never push to `main` directly.** Every change goes through a feature branch and PR.
2. **Branch from the latest `main`.** Never branch from another unmerged branch.
3. **Stay inside your zone.** Only modify files within your assigned zone (see `docs/ZONES.md`).
4. **Run the pre-PR checklist** before creating any PR.
5. **Never merge your own PR** — CI must pass green first.
6. **Follow the roadmap.** Before starting any feature work, read `.planning/roadmap.md` to understand the current milestone, active phases, and planned phases. Only build what is scoped in the roadmap. Do not skip phases, implement out-of-order, or work on `PLANNED` phases before prior phases are complete.

---

## Branch Naming

```
claude/<zone>/<short-description>
```

Examples:
```
claude/api-billing/hourly-billing-worker
claude/web-tenant/billing-ui
claude/gateway-acp/enforce-acp-permissions
claude/schema/add-payout-method-field
```

CI already runs on all `claude/**` branches.

---

## Early Branch Push — Signal Your Work In Progress

**Push your branch to GitHub as soon as you start working on a feature, even before any real code exists.**

This is required to prevent duplicate work across parallel agents or developers.

### When to push

| Moment | Action |
|--------|--------|
| You create a branch | Push immediately with an empty/init commit |
| You make your first real commit | Push again |
| You finish work | Push and open a draft PR |

### How

```bash
# 1. Create and switch to your branch
git checkout -b claude/<zone>/<short-description>

# 2. Push immediately with a WIP marker commit so the branch is visible on GitHub
git commit --allow-empty -m "chore(<scope>): WIP — <short description of what you are building>"
git push -u origin claude/<zone>/<short-description>
```

### Why this matters

- GitHub branch list is the shared "who is working on what" board.
- If no branch exists for a feature, another agent or developer may start the same work.
- An empty branch with a descriptive name costs nothing and prevents duplicate effort.

### Draft PR (optional but encouraged)

Open a **Draft PR** as soon as you push, with a title like `[WIP] feat(api-billing): hourly billing worker`. This surfaces your intent in the PR list and blocks accidental duplicate PRs.

```bash
gh pr create --draft --title "[WIP] feat(<scope>): <description>" --body "Work in progress — do not review yet."
```

Convert to ready when you pass the pre-PR checklist.

---

## Zone Rules

See `docs/ZONES.md` for the full ownership map.
