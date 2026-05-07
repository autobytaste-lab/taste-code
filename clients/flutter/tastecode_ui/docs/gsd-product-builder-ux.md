# GSD Product Builder UX Plan

## Goal

Turn TasteCode's existing chat-first macOS app into a guided product-builder experience for the GSD workflow. Users should be able to move from idea → planning docs → roadmap → autonomous build phases without needing to memorize `/gsd` slash commands.

## Product Promise

A user can open TasteCode, switch from default coding chat to **GSD Product Builder**, and see a clear app-building workflow:

1. **Plan** — capture product idea, target users, requirements, constraints, and success criteria.
2. **Roadmap** — generate or review `.planning/ROADMAP.md` and phase state.
3. **Build** — start/continue autonomous phase execution.
4. **Ship** — review changes, complete phase, and choose the next phase.

## Primary Users

- Solo builders who want to create an app from a rough idea.
- Developers improving an existing repo with a structured roadmap.
- Designers/builders copying a reference website's UX or flow into their own original product.
- TasteCode users who prefer visual workflow buttons over raw slash commands.

## Design Principles

- **Mode clarity:** Default chat and GSD Product Builder must feel distinct but not like separate apps.
- **No command memorization:** Every major `/gsd` action should have a visible button or guided prompt.
- **Plan-first:** Encourage users to create/read planning docs before autonomous build.
- **Workspace-aware:** Show project context and use existing `.planning` files when available.
- **Reversible:** Users can always switch back to default chat and edit the inserted command manually.

## Current Build Status

Implemented:

- Header mode switch between `Default` and `GSD`.
- Visible mode badge.
- GSD landing card replacing default welcome banner when GSD mode is active.
- GSD workflow rail: `Plan → Roadmap → Build → Ship`.
- Quick actions that insert documented `/gsd` commands.
- Stateful Product Builder tabs: `Home`, `New`, `Improve`, `Copy`, `Progress`, and `Advanced`.
- Guided new-product form with product type, build depth, idea field, and advanced details.
- Guided website-copy form with URL, feature/page, and fidelity controls.
- Planning-file awareness strip for `.planning/PROJECT.md`, `REQUIREMENTS.md`, `USE_CASES.md`, `ROADMAP.md`, and `STATE.md`.
- Visual roadmap preview with Review Roadmap and Start Build Session actions.
- Sidebar Product Builder shortcuts for New Product, Current Roadmap, and Build Session.
- Primary Product Builder buttons can run commands directly through the existing chat/runtime stream.
- Tests for mode labels, toggle behavior, tooltips, and prompt helpers.

## Target GSD Mode Layout

### Header

- Global `Default / GSD` mode toggle.
- Compact badge showing the current mode.
- Tooltip explains where the toggle goes next.

### Landing Hero

Content:

- Title: `GSD Product Builder`
- Subtitle: `Guided planning → roadmap → autonomous build, without memorizing slash commands.`
- Workflow rail:
  - `1 Plan` — Capture idea and constraints
  - `2 Roadmap` — Turn docs into phases
  - `3 Build` — Run the next phase
  - `4 Ship` — Review and complete

### Primary Action Cards

| Card | Purpose | Command |
| --- | --- | --- |
| Build a new app from an idea | Start planning a fresh app | `/gsd new "Build a macOS app for "` |
| Improve this project | Map current codebase and infer roadmap | `/gsd explore` |
| Copy a website style or flow | Plan from a reference URL | `/gsd copy https://example.com pricing page` |
| Check product progress | Inspect GSD automation status | `/gsd autonomous_status` |

### Secondary Chips

| Chip | Command |
| --- | --- |
| Review roadmap | `/gsd roadmap_analyze` |
| Begin phase 1 | `/gsd begin 1` |
| Start autonomous build | `/gsd start` |
| Complete phase | `/gsd complete 1` |
| Advanced `/gsd` | `/gsd ` |

## Next Client Build Steps

### Step 1 — Guided Plan Prompt Panel

Add a small panel in GSD mode above/below the composer that helps users fill a structured product brief before inserting `/gsd new ...`.

Fields/copy:

- Product idea
- Target users
- Must-have features
- Constraints

MVP interaction:

- Use lightweight preset chips instead of full forms.
- Clicking a preset inserts a stronger prompt, e.g.
  `/gsd new "Build a macOS app for indie developers to plan, run, and review autonomous coding phases"`

Status: implemented as a richer guided flow. Presets still insert editable prompts; the product-type/depth form can run `/gsd new auto=true ...` directly.

### Step 2 — Planning File Awareness

Show a compact status strip if `.planning/PROJECT.md`, `.planning/REQUIREMENTS.md`, `.planning/ROADMAP.md`, or `.planning/STATE.md` exist.

MVP interaction:

- Read workspace file tree already loaded by the UI if possible.
- Otherwise add a lightweight runtime endpoint later.
- Buttons: `Open roadmap`, `Analyze roadmap`, `Continue phase`.

Status: implemented from the existing workspace file tree. It detects the known `.planning` files and exposes Review/Progress actions.

### Step 3 — Phase Progress Surface

Represent the active roadmap phase in the right panel/todo area.

MVP interaction:

- Show current phase from `.planning/STATE.md` when available.
- Pair it with todo progress and latest tool-change summary.

### Step 4 — Website Copy Guided Prompt

Replace generic website copy insertion with a guided prompt card:

- URL
- Feature/page
- Fidelity

MVP command format:

`/gsd copy https://example.com pricing page fidelity="as similar as possible"`

Status: implemented with URL, feature/page, and fidelity controls.

### Step 5 — Review/Ship CTA

When a phase appears complete or changes exist:

- Show `Review changes`
- Show `Complete phase`
- Show `Start next phase`

## Acceptance Criteria

- GSD mode is visible and switchable from the main header.
- GSD mode shows a product-builder workflow, not just a generic chat prompt.
- All visible GSD actions insert valid documented slash commands.
- Default mode behavior remains unchanged.
- Flutter analyzer passes.
- Focused Flutter tests pass.

## Implementation Notes

- Keep helper functions public enough for unit tests where useful.
- Prefer pure helper functions for prompt construction.
- Keep UI additions local to `lib/main.dart` until the file is split into feature modules.
- Avoid backend changes until planning-file awareness requires reliable workspace state.
