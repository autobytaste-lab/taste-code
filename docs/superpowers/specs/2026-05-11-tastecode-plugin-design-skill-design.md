# TasteCode Plugin Design Skill Design

## Goal

Create an agent-usable AutoByTaste skill for TasteCode plugin creation and review. The skill will guide agents through an advisory contract for runtime safety and `tastecode_ui` right-panel UX consistency before they create, modify, or review plugins.

The intended skill name is `tastecode-plugin-design`.

## Scope

The skill applies to all TasteCode plugins. Every plugin must be evaluated against the runtime contract. Plugins that expose `tastecode_ui` right-sidebar tabs or actions must also be evaluated against the right-panel UI/UX contract.

The first version is advisory only. It will not add runtime gates, automated tests, Flutter UI changes, or plugin loader enforcement. It will define the agent workflow, checklists, and expected outputs so future implementation work can create a reusable `SKILL.md`.

## Skill frontmatter

The future skill should use frontmatter similar to:

```yaml
---
name: tastecode-plugin-design
description: "Use when creating or reviewing TasteCode plugins. Ensures runtime safety and tastecode_ui right-panel UX consistency."
---
```

## When agents should use the skill

Agents should use this skill before:

- adding a new plugin under `go/plugins/*`;
- modifying plugin runtime behavior;
- reviewing a plugin before merge or use;
- adding plugin-provided `tastecode_ui` right-sidebar tabs or actions;
- reviewing plugin-provided right-panel UI behavior.

## Required context exploration

The skill should require agents to inspect enough project context before making recommendations. At minimum, agents should check:

- the plugin folder and entry point;
- runtime behavior, inputs, outputs, and side effects;
- workspace or artifact locations used by the plugin;
- network, OAuth, deployment, file, shell, or privileged operations;
- plugin metadata or UI tab descriptors, when present;
- `tastecode_ui` right-panel patterns when the plugin exposes UI.

If the agent cannot inspect enough context, it must report what is missing rather than assume compliance.

## Runtime contract

The runtime contract applies to every TasteCode plugin. The skill should require agents to verify that each plugin:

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

For creation work, the agent should state the intended runtime contract before implementation. For review work, the agent should rate runtime compliance as `Pass`, `Needs work`, or `Blocking`.

## Right-panel UI/UX contract

The right-panel UI/UX contract applies only when a plugin exposes `tastecode_ui` right-sidebar UI.

The skill should require agents to verify that each plugin right-panel tab:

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

For creation work, the agent should design the tab state model and action list before implementation. For review work, the agent should compare the plugin UI against existing right-panel behavior and report mismatches. If the plugin has no right-panel UI, the UI/UX result is `Not applicable`.

## Creation workflow

The future `SKILL.md` should guide agents through this creation workflow:

1. Explore the existing project and plugin context.
2. Define the plugin purpose and boundaries.
3. State expected inputs, outputs, side effects, and artifact locations.
4. Identify privileged runtime operations and how they are surfaced to users.
5. Decide whether the plugin needs right-panel UI.
6. If UI is needed, define the tab title, icon, lifecycle states, action list, loading/error/disabled states, and fallback behavior.
7. Produce a short compliance note before coding or planning implementation.

## Review workflow

The future `SKILL.md` should guide agents through this review workflow:

1. Explore plugin files, entry points, metadata, and UI integration points.
2. Review the runtime contract.
3. Review the right-panel UI/UX contract when applicable.
4. Rate each contract as `Pass`, `Needs work`, `Blocking`, or `Not applicable`.
5. List exact files reviewed.
6. List risks and recommended next actions.

## Required output formats

For plugin creation, the skill output should include:

- plugin purpose and boundaries;
- runtime safety assumptions;
- expected inputs, outputs, side effects, and artifact locations;
- whether a right-panel tab is needed;
- tab title, icon, actions, states, and fallback behavior when UI exists;
- known risks or open questions before implementation.

For plugin review, the skill output should include:

- runtime contract rating: `Pass`, `Needs work`, or `Blocking`;
- right-panel UI/UX rating: `Pass`, `Needs work`, `Blocking`, or `Not applicable`;
- files reviewed;
- specific risks found;
- recommended next action.

## Error handling and advisory severity

The skill should treat blocking runtime issues as blockers for plugin creation or review until resolved. UI/UX issues can be marked `Needs work` unless they hide risky runtime behavior, destructive actions, permissions, or errors. Those cases should be `Blocking`.

The agent must not silently proceed when the contract is violated. It must report the violation, explain the risk, and recommend the next action.

## Testing and future enforcement

The first implementation of this skill is advisory and should not require tests by itself. The skill may recommend tests when risks are found.

Future work may add:

- plugin manifest validation;
- runtime contract unit tests;
- plugin loader warnings or gates;
- Flutter right-panel widget tests;
- CI checks for plugin metadata and UI descriptors.

These enforcement mechanisms are intentionally out of scope for the first `SKILL.md` implementation.

## Acceptance criteria for implementation planning

A future implementation plan should create a `SKILL.md` that:

- can be invoked by agents for both plugin creation and plugin review;
- includes creation and review workflows;
- includes runtime and right-panel UI/UX checklists;
- preserves advisory-only behavior;
- produces clear compliance output;
- avoids making code, runtime, UI, or test changes unless a later plan explicitly approves them.
