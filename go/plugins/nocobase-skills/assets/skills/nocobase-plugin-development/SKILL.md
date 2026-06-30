---
name: nocobase-plugin-development
description: Build custom NocoBase plugins for backend services, UI blocks, actions, integrations, and reusable extensions.
---
# NocoBase Plugin Development

Use this skill when built-in NocoBase configuration is not enough and a custom plugin is required.

## When to create a plugin

Create a plugin for custom server APIs, custom collection behavior, external integrations, reusable UI blocks, new action types, workflow extensions, or project-specific packages that should be versioned and tested.

## Implementation guidance

- Locate the NocoBase project/plugin package structure before editing.
- Keep plugin responsibilities small and named by domain capability.
- Define server-side resources/actions for backend behavior.
- Define client-side providers, blocks, routes, or settings screens only when needed.
- Register plugin capabilities explicitly and document configuration.
- Include migrations or schema setup for collections owned by the plugin.
- Add smoke tests or scripted checks for plugin loading and critical actions.

## Deliverables

Return package names, files to create/edit, registration points, required dependencies, example code snippets, and startup/test commands.
