---
name: using-nocobase
description: Use when a user wants TasteCode to build or modify an app using the open-source NocoBase low-code platform.
---
# Using NocoBase

Use this skill when the task is about building a NocoBase project, customizing an existing NocoBase app, or deciding which NocoBase extension path to use.

## Default workflow

1. Clarify the business domain, target users, roles, and core records.
2. Translate requirements into NocoBase collections, fields, relations, pages, blocks, actions, workflows, and permissions.
3. Prefer declarative NocoBase configuration for ordinary CRUD/admin applications.
4. Use custom plugin development when requirements need backend services, custom UI blocks, new actions, integrations, or reusable package behavior.
5. Keep generated code aligned with the open-source NocoBase repository conventions at https://github.com/nocobase/nocobase.

## Output style

Return concrete implementation steps, suggested file/package locations, schema/config snippets when useful, migration notes, and verification commands.
