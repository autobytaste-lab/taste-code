# GSD to TasteCode TUI Integration Plan

## Purpose

Make the GSD workflow visible and easy to use from the TasteCode terminal UI so a user can go from an idea to a runnable product through one guided loop:

1. describe the product,
2. choose a pre-selected product path,
3. confirm the generated plan,
4. start guided build execution,
5. watch progress in plain language,
6. preview or inspect the product,
7. continue until the product is built and verified.

The primary design goal is **non-technical convenience**: users should not need to know slash commands, JSON payloads, plugins, agents, phases, branches, or test commands. The TUI should offer pre-selected steps with safe defaults, explain each step in everyday language, and keep advanced controls available but hidden behind an "Advanced" option.

This plan focuses on the Go TasteCode TUI (`go/internal/tui`) and slash-command/runtime integration (`go/internal/commands`, `go/internal/runtime`) with the bundled GSD plugin (`go/plugins/gsd`).

## SSD: Simplified Step Design for Non-Technical Users

The SSD is the default user journey for GSD inside TasteCode. It should feel like a setup wizard, not a developer console.

### Core principle

At every point, the user should be able to continue by selecting one of a few numbered choices:

```text
What do you want to do?

1. Build a new app from an idea
2. Improve this existing project
3. Copy the style or flow of a website
4. Check progress on my product
5. Open advanced commands

Press 1-5, or type your idea.
```

The system translates those choices into the right `/gsd` or `/automation` commands internally.

### Default non-technical product flow

```text
Step 1 of 6: Choose what you want to build
  1. New app or website
  2. Automation tool
  3. AI assistant/chatbot
  4. Dashboard/admin panel
  5. Mobile or desktop app
  6. Not sure — help me choose

Step 2 of 6: Describe it in one sentence
  Example: "An app for freelancers to track invoices and payments"

Step 3 of 6: Pick a simple starting plan
  1. Fast prototype — build the smallest useful version
  2. Polished MVP — include onboarding, design, and testing
  3. Business-ready — include auth, payments, analytics, and docs

Step 4 of 6: Confirm what TasteCode will create
  - Product plan
  - Requirements
  - Roadmap
  - First build phase
  - Verification checklist

Step 5 of 6: Build it
  1. Start building now
  2. Review the plan first
  3. Change answers

Step 6 of 6: Review results
  1. Preview or run the product
  2. Continue next build step
  3. Ask TasteCode to fix issues
```

### Pre-selected path mapping

| User choice | Internal action | Hidden command equivalent |
| --- | --- | --- |
| Build a new app from an idea | Create planning docs with safe defaults | `/gsd new auto=true "<idea>"` |
| Improve this existing project | Map codebase and infer roadmap | `/gsd explore` |
| Copy style or flow of a website | Start website reference workflow | `/gsd copy <url> <feature>` |
| Check progress | Read roadmap/state/automation status | `/gsd status` and `/automation status` |
| Review the plan first | Show roadmap summary | `/gsd roadmap_analyze` |
| Start building now | Start preferred TasteCode automation | `/automation` |
| Continue next build step | Continue current automation/phase | `/automation continue` or `/gsd next` |
| Mark step done | Complete current phase | `/gsd complete <phase>` |
| Fix issues | Run debug/improve workflow | `/gsd debug` or `/gsd improve` |

### Language rules

Use product language, not implementation language:

| Avoid saying | Say instead |
| --- | --- |
| Execute phase | Build step |
| Agent lane | Helper |
| Artifact | File or result |
| Roadmap phase | Product step |
| Tool payload | Action details |
| Plugin | Built-in workflow |
| Autonomous run | Build session |
| Completion criteria | Done checklist |
| Error stack | What went wrong |

### Screen model

The TUI should show a simple card for the current step:

```text
Build Session: Invoice Tracker

Current step: Create the product plan
Status: Ready to review

TasteCode prepared:
✓ Product summary
✓ Requirements
✓ 5-step build roadmap
✓ First-step checklist

Recommended next action:
1. Start building now
2. Review the plan
3. Change the idea
4. Advanced details
```

### Safe defaults

For non-technical users, default to:

- `auto=true` for initial planning unless the user asks for detailed questions.
- `/automation` as the preferred build command instead of direct GSD automation.
- Plain-language summaries instead of raw JSON or markdown dumps.
- One recommended next step, plus at most three alternatives.
- Visible paths only after explaining what the file is for.
- Confirmation before destructive actions, dependency installs, large rewrites, external services, payments, deployment, or credential use.

### Advanced escape hatch

Every guided screen may include:

```text
4. Advanced details
```

Advanced details can show:

- exact slash command,
- generated planning file paths,
- raw plugin result,
- phase number,
- automation run id,
- test command,
- changed files.

Advanced mode should never be required for the default product-build path.


## Current State

TasteCode already has most backend pieces required for GSD-driven product building:

- `/gsd` slash command registered by `CommandRegistry`.
- `/automation` slash command for roadmap-driven autonomous work.
- GSD plugin actions for:
  - `new_project` / `bootstrap_project`,
  - `explore_codebase`,
  - `roadmap_analyze`,
  - `state`,
  - `begin_phase`,
  - `complete_phase`,
  - `autonomous_start`, `autonomous_status`, `autonomous_next`,
  - `copy_website`.
- GSD planning files under `.planning/`:
  - `PROJECT.md`,
  - `REQUIREMENTS.md`,
  - `USE_CASES.md`,
  - `ROADMAP.md`,
  - `STATE.md`,
  - phase folders under `.planning/phases/`.
- User-facing docs:
  - `go/plugins/gsd/README.md`,
  - `go/docs/gsd-tutorial.md`.
- TUI support for slash-command submission, streaming output, workforce status, and compact tool blocks.

The missing product experience is a first-class TUI workflow view that makes GSD feel like a guided product builder instead of only a plugin command surface.

## User Goals

### New product builder

As a user, I want to type a product idea and see TasteCode guide me through GSD planning and execution without needing to understand every plugin action.

Expected flow:

```text
/gsd new "Build a local-first invoice tracker for freelancers"
```

Then the TUI should show:

- the current discovery question,
- suggested answer chips or numbered choices,
- current planning progress,
- files that will be generated,
- next recommended command.

After planning:

```text
/gsd start
```

or:

```text
/automation
```

The TUI should show the current roadmap phase, active agents/teams, status, artifacts, and next action.

### Existing project builder

As a user with an existing repo, I want to map the codebase and convert it into GSD planning docs.

Expected flow:

```text
/gsd explore
/gsd roadmap
/automation
```

The TUI should clearly display discovered stack, use cases, risks, roadmap phases, and whether the first phase can start.

### Workflow inspector

As a user, I want to understand what GSD is doing at any moment.

Expected flow:

```text
/gsd status
/automation status
/gsd roadmap_analyze
```

The TUI should render compact cards instead of raw JSON by default, with enough detail to find generated docs and persisted state.

## Recommended Product-Build Workflow

### 1. Start TasteCode from the product workspace

```sh
cd /path/to/product
tastecode
```

Confirm the cwd in the TUI footer or with:

```text
/status
```

### 2. Create or discover planning context

For a new product:

```text
/gsd new "Build <product idea>"
```

For fast non-interactive planning:

```text
/gsd new auto=true "Build <product idea>"
```

For an existing codebase:

```text
/gsd explore
```

Expected artifacts:

```text
.planning/PROJECT.md
.planning/REQUIREMENTS.md
.planning/USE_CASES.md
.planning/ROADMAP.md
.planning/STATE.md
.planning/codebase/*.md
```

### 3. Review the generated plan

```text
/gsd roadmap
/gsd roadmap_analyze
/gsd state
```

The TUI should show:

- project name,
- objective,
- phase table,
- current phase,
- completed phases,
- blocked or missing artifacts,
- recommended next command.

### 4. Build through autonomous phases

Preferred TasteCode-owned execution:

```text
/automation
```

Direct GSD plugin execution:

```text
/gsd autonomous_start
/gsd status
/gsd next
```

The TUI should show:

- active run id,
- phase number and name,
- phase directory,
- agent/team status,
- recently produced files,
- tests or verification status,
- next action.

### 5. Complete and continue phases

```text
/gsd complete 1
/automation continue
```

The TUI should update `.planning/STATE.md`, mark the roadmap phase complete, and start or recommend the next phase.

### 6. Finish with QA and docs

The final phase should require:

- relevant tests or smoke checks,
- updated usage docs,
- known limitations,
- manual verification notes,
- final product run instructions.

## TUI Integration Requirements

### A. SSD home menu

When a non-technical user opens the product builder, the default screen should be a numbered menu, not a command prompt:

```text
What do you want to do?

1. Build a new app from an idea
2. Improve this existing project
3. Copy the style or flow of a website
4. Check progress on my product
5. Open advanced commands
```

Acceptance criteria:

- Pressing `1` starts a new-product guided flow.
- Pressing `2` starts existing-project discovery.
- Pressing `3` asks only for website URL and target page/feature.
- Pressing `4` shows current build/session status.
- Pressing `5` reveals slash commands and raw details.
- Users can complete the happy path without typing `/gsd`, `/automation`, or file paths.

### B. Pre-selected step cards

Each guided screen should use a small set of pre-selected options:

- 3-6 choices maximum.
- First choice is the safest recommended default.
- Last choice is usually "Change answers" or "Advanced details".
- Choices can be selected by number.
- Free text is allowed only when useful, such as entering the product idea or website URL.

Example:

```text
Pick a starting plan:

1. Fast prototype — quickest useful version
2. Polished MVP — better design, onboarding, and testing
3. Business-ready — auth, payments, analytics, docs
4. Help me choose
```

### C. GSD command suggestions

Advanced users can still type `/gsd `. Suggestions should include the common product-build path:

```text
new "Build ..."
new auto=true "Build ..."
explore
roadmap
roadmap_analyze
state
start
autonomous_start
status
next
complete 1
copy https://example.com <feature>
```

Each suggestion should have a short description in the autocomplete detail area if supported.

### D. Compact GSD workflow renderer

For known GSD actions, render structured output as workflow cards:

- `new_project` / `bootstrap_project`: planning docs created, missing docs, next command.
- `explore_codebase`: stack summary, codebase docs, inferred use cases, roadmap status.
- `roadmap_analyze`: phase table with status and next incomplete phase.
- `state`: current phase, phase dir, status, last update.
- `autonomous_status`: run id, phase, team status, artifact readiness.
- `complete_phase`: completed phase, updated roadmap/state, next phase.
- `copy_website`: source URL, target feature, copy session path, implementation checklist.

Raw JSON should remain accessible through `/plugin run gsd ...` or a verbose/debug mode.

### E. Product-builder empty state

When TasteCode starts in a workspace without `.planning/ROADMAP.md`, the TUI should show a gentle hint:

```text
No GSD roadmap found.
Start a product plan with:
  /gsd new "Build ..."
or run end-to-end automation with:
  /automation
```

This should not block normal chat usage.

### F. Planning artifact links

Whenever GSD creates or updates docs, the TUI should show relative paths users can open:

```text
.planning/PROJECT.md
.planning/REQUIREMENTS.md
.planning/ROADMAP.md
.planning/STATE.md
```

For terminals that support file links, make paths clickable later; for now plain relative paths are enough.

### G. Guided next action

Every compact GSD render should end with one recommended next action:

- After `/gsd new`: `/gsd roadmap` or `/automation`.
- After `/gsd explore`: `/gsd roadmap_analyze`.
- After `/gsd roadmap_analyze`: `/automation` or `/gsd start`.
- After a phase completes: `/automation continue` or `/gsd next`.
- When all phases are complete: inspect final docs and run final verification.

### H. Discovery question display

Interactive `/gsd new` should display:

- the current planning field,
- the assistant-generated question,
- numbered suggested answers,
- examples of valid custom answers,
- progress through discovery fields.

The answer flow should stay simple:

```text
/gsd answer 1
/gsd answer "custom answer"
/gsd discovery status
```

## Implementation Phases

### Phase 1: Build the SSD guided shell

Deliverables:

- Add an SSD product-builder entry point in the TUI.
- Render the numbered home menu:
  - build a new app from an idea,
  - improve this existing project,
  - copy a website style or flow,
  - check progress,
  - open advanced commands.
- Store the selected path and current step in TUI state.
- Translate number choices into existing `/gsd` and `/automation` actions internally.
- Add plain-language labels for GSD concepts using the SSD language rules.

Acceptance criteria:

- A non-technical user can start from the home menu and reach planning without typing a slash command.
- Every screen has a recommended numbered option.
- Every screen has no more than six visible options.
- Advanced details are available but not required.
- The happy path defaults to `auto=true` planning and `/automation` execution.

### Phase 2: Document and normalize the supported workflow

Deliverables:

- Keep `go/docs/gsd-tutorial.md` as the end-user walkthrough.
- Add this integration plan as the implementation guide.
- Ensure `go/plugins/gsd/README.md` links to user docs and mentions TUI workflow rendering.

Acceptance criteria:

- A contributor can understand the intended GSD-to-TUI product build flow from docs alone.
- Commands in docs match implemented slash commands.

### Phase 3: Improve `/gsd` command UX

Deliverables:

- Audit `handleGSD` argument aliases.
- Ensure common forms work:
  - `/gsd new "Build ..."`,
  - `/gsd new auto=true "Build ..."`,
  - `/gsd explore`,
  - `/gsd roadmap`,
  - `/gsd start`,
  - `/gsd status`,
  - `/gsd next`,
  - `/gsd complete 1`.
- Add or update tests in `go/internal/commands/slash_commands_test.go`.

Acceptance criteria:

- All recommended commands produce deterministic plugin payloads or useful user-facing errors.
- Missing plugin/tool cases explain how to run `/plugin list`, `/plugin tools`, and `/plugin enable gsd`.

### Phase 4: Render GSD workflow cards in the TUI

Deliverables:

- Add compact render helpers for GSD result payloads.
- Show phase tables, state summaries, artifact paths, and next action hints.
- Preserve raw tool output in detailed mode or generic plugin mode.
- Add TUI snapshot/unit tests in `go/internal/tui/bubble_repl_test.go`.

Acceptance criteria:

- `/gsd status` displays a readable workflow summary.
- `/gsd roadmap_analyze` displays roadmap phases and next phase.
- `/gsd new` displays created planning docs and next command.
- Long JSON payloads do not dominate the terminal screen.

### Phase 5: Add startup awareness for product-build state

Deliverables:

- Detect whether `.planning/ROADMAP.md` and `.planning/STATE.md` exist in `BubbleREPLConfig.CWD`.
- Show a non-invasive empty-state hint when no roadmap exists.
- Show current GSD phase/run hint when planning docs exist.

Acceptance criteria:

- Empty workspaces suggest `/gsd new` and `/automation`.
- Planned workspaces suggest `/gsd status` or `/automation status`.
- Existing normal TUI footer/status behavior is not broken.

### Phase 6: Tighten automation handoff

Deliverables:

- Clarify the difference between `/automation` and `/gsd autonomous_start` in UI messages.
- When users finish plugin planning, recommend `/automation` as the preferred TasteCode-owned execution path.
- When users call direct GSD automation, show state under `.tastecode/gsd/automation`.

Acceptance criteria:

- Users can tell which automation state store is being used.
- No command silently switches between `.tastecode/automation` and `.tastecode/gsd/automation` without showing it.

### Phase 7: End-to-end product-build smoke test

Deliverables:

- Add a manual or automated smoke scenario:

```text
/gsd new auto=true "Build a tiny CLI todo app"
/gsd roadmap_analyze
/automation
/automation status
```

- Verify generated planning docs and TUI summaries.
- Record known limitations.

Acceptance criteria:

- A fresh workspace can be planned from the TUI.
- The roadmap can be inspected from the TUI.
- Autonomous execution can start or provide a clear actionable error.
- The TUI displays artifact paths and next action after each step.

## Testing Plan

### Command tests

Add or maintain tests for:

- GSD shortcut parsing and aliases.
- JSON payload generation for generic plugin calls.
- Helpful errors when plugin manager is nil, plugin disabled, or tool missing.
- Discovery answer parsing for numbered and custom answers.

Likely file:

```text
go/internal/commands/slash_commands_test.go
```

### TUI tests

Add or maintain tests for:

- command suggestions containing GSD product-build commands,
- compact GSD renderer output,
- empty planning hint,
- workflow status rendering with phase and artifact paths.

Likely file:

```text
go/internal/tui/bubble_repl_test.go
```

### Plugin tests

Add or maintain tests for:

- planning file generation,
- existing docs not overwritten unexpectedly,
- roadmap analysis,
- phase begin/complete updates,
- status payload shape consumed by TUI renderers.

Likely areas:

```text
go/plugins/gsd/tools/gsd.py
go/internal/runtime/tool_executor_test.go
```

### Manual smoke checks

From the Go workspace:

```sh
cd go
go test ./internal/commands ./internal/tui ./internal/runtime
```

From a temporary product workspace:

```text
/gsd new auto=true "Build a simple markdown journal app"
/gsd roadmap_analyze
/automation
/automation status
```

## Open Questions

1. Should `/automation` automatically call GSD bootstrap when no roadmap exists, or should it only recommend `/gsd new` first?
2. Should direct GSD automation remain a user-visible path, or should the TUI strongly steer users toward `/automation`?
3. Should GSD workflow cards live in `commands` as preformatted output or in `tui` as semantic rendering?
4. Should generated planning docs be shown in a dedicated side panel later, or remain inline in the chat history?
5. Should the Flutter TasteCode UI consume the same compact GSD runtime model as the terminal TUI?

## Recommended Architecture Decision

Prefer this split:

- `go/plugins/gsd/tools/gsd.py`: owns GSD state and artifact generation.
- `go/internal/commands/slash_commands.go`: owns slash parsing, aliases, and plugin invocation.
- `go/internal/commands`: may normalize plugin outputs into stable text/JSON summaries.
- `go/internal/tui/bubble_repl.go`: owns terminal presentation and suggestions.
- `go/docs/gsd-tutorial.md`: user walkthrough.
- `go/docs/gsd-tui-integration-plan.md`: implementation plan and acceptance criteria.

This keeps GSD usable through generic plugin APIs while allowing the TUI to provide a product-builder experience.

## Definition of Done

The integration is done when a user can start TasteCode in an empty folder, type one GSD command, and always know:

- what planning step they are in,
- which files were created,
- what roadmap phase is next,
- whether automation is running,
- where to inspect state,
- which command to run next,
- how to verify the built product.
