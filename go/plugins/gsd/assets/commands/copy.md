# /gsd copy

Analyze a public website URL and implement an original, high-fidelity version of the relevant UX, style, and feature behavior in the current project.

## Usage

`/gsd copy <url> [feature|style|page focus]`

Examples:

- `/gsd copy https://example.com pricing page`
- `/gsd copy https://example.com mode=style`
- `/gsd copy https://example.com fidelity="as similar as possible"`
- `/gsd copy https://example.com feature="interactive onboarding flow"`

## Behavior

1. Creates a persistent session under `.planning/copy/`.
2. Records source URL, objective, fidelity target, reference captures, style notes, layout/component map, feature map, implementation plan, QA, and review evidence.
3. Starts a live assistant implementation turn that should inspect the website, inspect the current codebase, and build the closest feasible original implementation.

## High-Fidelity Contract

- Default target is as similar as possible within legal, brand, and project constraints.
- Capture the reference first: desktop and mobile screenshots when browser tooling is available, plus HTML/CSS/source notes.
- Match layout geometry, section order, spacing scale, typography, colors, borders, radii, shadows, density, responsive breakpoints, and visible interaction states.
- Recreate or replace restricted logos, brand marks, private assets, and protected copy while preserving structure and visual intent.
- Compare the local implementation against the reference and iterate on visible differences before final handoff.

## Guardrails

- Use the website as a public reference for product behavior, layout, interaction, visual rhythm, and visual fidelity.
- Do not copy proprietary source code, private assets, trademarks, logos, or protected copy unless the user explicitly owns or has rights to them.
- Prefer the current repository stack and styling system over adding new dependencies.
