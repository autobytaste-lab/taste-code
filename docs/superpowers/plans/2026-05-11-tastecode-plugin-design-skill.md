# TasteCode Plugin Design Skill Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a reusable AutoByTaste `SKILL.md` that agents can use when creating or reviewing TasteCode plugins for runtime safety and `tastecode_ui` right-panel UX consistency.

**Architecture:** Create one new bundled AutoByTaste skill under `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-design/SKILL.md`. The skill is documentation/workflow only: advisory guidance, creation and review workflows, runtime and right-panel checklists, and structured outputs. Verification uses existing AutoByTaste plugin loading/search behavior; no runtime, Flutter, or plugin loader code changes are needed.

**Tech Stack:** Markdown, AutoByTaste bundled skill assets, existing `AutoByTaste` tool/load/search behavior, git.

---

## File Structure

- Create: `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-design/SKILL.md`
  - Defines the new agent-usable skill frontmatter, usage guidance, context exploration, runtime contract, right-panel UI/UX contract, creation workflow, review workflow, output formats, and advisory severity.
- No production Go, Python, Dart, Flutter, runtime loader, plugin manifest, or test files are modified in this first implementation.

---

### Task 1: Add the bundled TasteCode plugin design skill

**Files:**
- Create: `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-design/SKILL.md`

- [ ] **Step 1: Create the skill directory**

Run:

```bash
mkdir -p /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-design
```

Expected: command exits successfully with no output.

- [ ] **Step 2: Write the new `SKILL.md`**

Create `/Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-design/SKILL.md` with exactly this content:

```markdown
---
name: tastecode-plugin-design
description: "Use when creating or reviewing TasteCode plugins. Ensures runtime safety and tastecode_ui right-panel UX consistency."
---

# TasteCode Plugin Design

Use this skill when creating, modifying, or reviewing TasteCode plugins.

This is an advisory workflow skill. It helps agents identify runtime safety risks and `tastecode_ui` right-panel UX issues before implementation or review is considered complete. It does not add runtime gates, tests, or loader enforcement by itself.

## When To Use This Skill

Use this skill before:

- adding a new plugin under `go/plugins/*`;
- modifying plugin runtime behavior;
- reviewing a plugin before merge or use;
- adding plugin-provided `tastecode_ui` right-sidebar tabs or actions;
- reviewing plugin-provided right-panel UI behavior.

If the plugin has no right-panel UI, still use the runtime contract and mark the UI/UX result as `Not applicable`.

## Required Context Exploration

Before making recommendations, inspect enough project context to understand the plugin contract.

Check:

1. Plugin folder and entry point.
2. Runtime behavior, inputs, outputs, and side effects.
3. Workspace or artifact locations used by the plugin.
4. Network, OAuth, deployment, file, shell, or other privileged operations.
5. Plugin metadata or UI tab descriptors, when present.
6. Existing `tastecode_ui` right-panel patterns when the plugin exposes UI.

If you cannot inspect enough context, report what is missing. Do not assume compliance.

## Runtime Contract For All Plugins

Every TasteCode plugin must satisfy this runtime contract.

Verify that the plugin:

- has a clear, narrow purpose and does not mix unrelated workflows;
- uses explicit inputs and predictable outputs;
- reports errors as structured, user-actionable messages;
- avoids crashing or hiding failures;
- does not expose secrets, tokens, private paths, or local session data in normal output;
- does not bypass TasteCode permission, provider-routing, tool-use, workspace, or sandbox expectations;
- avoids long blocking work unless progress is visible or the workflow is explicitly background/deferred;
- keeps generated artifacts in expected workspace or planning locations;
- treats network, OAuth, deployment, file access, and shell execution as privileged operations that must be visible and explainable;
- is reviewable from its entry point, dependencies, and side effects.

For creation work, state the intended runtime contract before implementation.

For review work, rate runtime compliance as `Pass`, `Needs work`, or `Blocking`.

## Right-Panel UI/UX Contract

This contract applies only when a plugin exposes `tastecode_ui` right-sidebar UI.

Verify that each plugin right-panel tab:

- has a short, recognizable title and icon;
- has one clear purpose;
- uses compact right-panel density instead of a full-page landing-page layout;
- supports expected tab lifecycle behavior: available, open, selected, close, and restore when applicable;
- provides clear empty, loading, success, error, and disabled states;
- keeps long-running actions explicit and visible;
- uses action labels that explain what will happen before runtime work starts;
- does not hide permissions, network access, file writes, deployments, shell execution, or destructive behavior behind vague labels;
- keeps the center conversation focused on chat and uses the right panel as supporting context;
- follows existing TasteCode visual conventions such as subdued panels, clear headers, small status chips, safe spacing, and readable action hierarchy;
- degrades gracefully when the plugin is disabled, disconnected, unavailable, or missing data;
- avoids plugin-specific global UI state unless the right-panel contract cannot represent the workflow.

For creation work, design the tab state model and action list before implementation.

For review work, compare the plugin UI against existing right-panel behavior and report mismatches.

If the plugin has no right-panel UI, mark this section `Not applicable`.

## Creation Workflow

When creating or modifying a plugin:

1. Explore the existing project and plugin context.
2. Define the plugin purpose and boundaries.
3. State expected inputs, outputs, side effects, and artifact locations.
4. Identify privileged runtime operations and how they are surfaced to users.
5. Decide whether the plugin needs right-panel UI.
6. If UI is needed, define the tab title, icon, lifecycle states, action list, loading/error/disabled states, and fallback behavior.
7. Produce a compliance note before coding or planning implementation.

### Creation Output Format

Use this format:

```markdown
## TasteCode Plugin Design Compliance

**Mode:** Creation
**Plugin:** <plugin name or path>

### Purpose And Boundaries
- Purpose: ...
- In scope: ...
- Out of scope: ...

### Runtime Contract
- Inputs: ...
- Outputs: ...
- Side effects: ...
- Artifact locations: ...
- Privileged operations: ...
- Runtime rating: Pass | Needs work | Blocking
- Notes: ...

### Right-Panel UI/UX Contract
- Applies: Yes | No
- Tab title/icon: ...
- States: ...
- Actions: ...
- Fallback behavior: ...
- UI/UX rating: Pass | Needs work | Blocking | Not applicable
- Notes: ...

### Risks And Next Action
- Risks: ...
- Next action: ...
```

Replace every placeholder with concrete information. If information is unknown, say what file or decision is missing.

## Review Workflow

When reviewing a plugin:

1. Explore plugin files, entry points, metadata, and UI integration points.
2. Review the runtime contract.
3. Review the right-panel UI/UX contract when applicable.
4. Rate each contract as `Pass`, `Needs work`, `Blocking`, or `Not applicable`.
5. List exact files reviewed.
6. List risks and recommended next actions.

### Review Output Format

Use this format:

```markdown
## TasteCode Plugin Design Review

**Mode:** Review
**Plugin:** <plugin name or path>

### Files Reviewed
- `path/to/file`

### Runtime Contract
**Rating:** Pass | Needs work | Blocking

- Finding: ...
- Risk: ...
- Required action: ...

### Right-Panel UI/UX Contract
**Rating:** Pass | Needs work | Blocking | Not applicable

- Finding: ...
- Risk: ...
- Required action: ...

### Recommendation
Proceed | Proceed with follow-up | Do not proceed until blocking issues are fixed
```

Replace every placeholder with concrete information. If a section has no findings, write `No issues found.`

## Advisory Severity Rules

Use these severity rules consistently:

- `Pass`: the inspected plugin satisfies the relevant contract.
- `Needs work`: the plugin has a non-blocking gap that should be fixed or tracked.
- `Blocking`: the plugin has a runtime safety issue, hidden privileged behavior, destructive ambiguity, secret exposure, permission bypass, or UI that hides risky behavior.
- `Not applicable`: the plugin has no right-panel UI, so the right-panel UI/UX contract does not apply.

Blocking runtime issues stop plugin creation or review until resolved.

UI/UX issues can be `Needs work` unless they hide risky runtime behavior, destructive actions, permissions, or errors. Those cases are `Blocking`.

Do not silently proceed when the contract is violated. Report the violation, explain the risk, and recommend the next action.

## Testing And Future Enforcement

This skill is advisory. It may recommend tests when risks are found, but it does not require adding tests during the skill invocation unless a separate approved implementation plan requires them.

Future work may add:

- plugin manifest validation;
- runtime contract unit tests;
- plugin loader warnings or gates;
- Flutter right-panel widget tests;
- CI checks for plugin metadata and UI descriptors.

Those enforcement mechanisms are outside this skill's first implementation.
```

Expected: file exists with valid YAML frontmatter and Markdown content.

- [ ] **Step 3: Inspect the created file**

Run:

```bash
sed -n '1,260p' /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-design/SKILL.md
```

Expected: output starts with:

```text
---
name: tastecode-plugin-design
description: "Use when creating or reviewing TasteCode plugins. Ensures runtime safety and tastecode_ui right-panel UX consistency."
---
```

Expected: output includes these headings:

```text
# TasteCode Plugin Design
## When To Use This Skill
## Required Context Exploration
## Runtime Contract For All Plugins
## Right-Panel UI/UX Contract
## Creation Workflow
## Review Workflow
## Advisory Severity Rules
## Testing And Future Enforcement
```

- [ ] **Step 4: Commit the new skill**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-design/SKILL.md
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add tastecode plugin design skill"
```

Expected: commit succeeds and includes only `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-design/SKILL.md`.

---

### Task 2: Verify the skill is discoverable by the AutoByTaste plugin

**Files:**
- Read: `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-design/SKILL.md`

- [ ] **Step 1: Load the skill through the AutoByTaste tool**

Run this in the TasteCode session using the available AutoByTaste tool:

```text
/AutoByTaste load tastecode-plugin-design
```

If using direct tool access instead of a slash command, call the AutoByTaste tool with:

```json
{
  "action": "load",
  "name": "tastecode-plugin-design"
}
```

Expected: the tool returns `ok: true`, `name: tastecode-plugin-design`, and the skill content from `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-design/SKILL.md`.

- [ ] **Step 2: Search for the skill through the AutoByTaste tool**

Run this in the TasteCode session using the available AutoByTaste tool:

```text
/AutoByTaste search "plugin design"
```

If using direct tool access instead of a slash command, call the AutoByTaste tool with:

```json
{
  "action": "search",
  "query": "plugin design",
  "max_results": 10
}
```

Expected: search results include `tastecode-plugin-design`.

- [ ] **Step 3: Scan for unfinished-marker text in the new skill**

Run:

```bash
grep -nE 'UNFINISHED_MARKER_A|UNFINISHED_MARKER_B|UNFINISHED_MARKER_C' /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-design/SKILL.md || true
```

Expected: no output. Lines inside output templates may include literal `...`; those are acceptable because they instruct agents to replace placeholders in their own reports.

- [ ] **Step 4: Check repository status**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
```

Expected: no uncommitted changes from this plan remain. Pre-existing unrelated working-tree changes may still appear; do not stage or modify them.

---

## Plan Self-Review

Spec coverage:

- Agent-usable `SKILL.md`: Task 1 creates `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-design/SKILL.md`.
- Creation and review support: Task 1 includes separate creation and review workflows plus output formats.
- Runtime safety contract: Task 1 includes `Runtime Contract For All Plugins`.
- `tastecode_ui` right-panel UX consistency: Task 1 includes `Right-Panel UI/UX Contract`.
- Advisory-only behavior: Task 1 includes advisory severity and future enforcement sections; no code/test/runtime gates are modified.
- Clear compliance output: Task 1 includes concrete creation and review output formats.
- No code/runtime/UI/test changes: File structure and tasks only create the skill Markdown file.
- Discoverability: Task 2 verifies load/search through the AutoByTaste tool.

Placeholder scan:

- The plan contains no unfinished-marker text.
- The new skill content intentionally contains `...` in output templates and immediately instructs agents to replace every placeholder with concrete information. This is part of the skill's reporting format, not an incomplete plan step.

Type/path consistency:

- Skill name is consistently `tastecode-plugin-design`.
- Skill file path is consistently `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-design/SKILL.md`.
- Commit message is consistently `feat: add tastecode plugin design skill`.
