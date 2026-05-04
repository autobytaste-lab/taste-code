# /gsd copy

Analyze a public website URL and implement an original version of the relevant UX, style, and feature behavior in the current project.

## Usage

`/gsd copy <url> [feature|style|page focus]`

Examples:

- `/gsd copy https://example.com pricing page`
- `/gsd copy https://example.com mode=style`
- `/gsd copy https://example.com feature="interactive onboarding flow"`

## Behavior

1. Creates a persistent session under `.planning/copy/`.
2. Records source URL, objective, style notes, feature map, implementation plan, QA, and review evidence.
3. Starts a live assistant implementation turn that should inspect the website, inspect the current codebase, and build an original implementation.

## Guardrails

- Use the website as a public reference for product behavior, layout, interaction, and visual rhythm.
- Do not copy proprietary source code, private assets, trademarks, logos, or protected copy unless the user explicitly owns or has rights to them.
- Prefer the current repository stack and styling system over adding new dependencies.
