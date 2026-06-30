---
name: build-nocobase-project
description: Plan and build a complete NocoBase project from product requirements.
---
# Build a NocoBase Project

Use this skill to turn a product request into a NocoBase application plan and implementation checklist.

## Process

1. Identify domains and collections: entities, fields, indexes, relations, attachments, trees, and audit fields.
2. Identify pages and blocks: table, form, detail, calendar, kanban, chart, and custom blocks.
3. Identify actions: create, update, delete, import/export, batch actions, approvals, notifications, and custom action handlers.
4. Identify automations: workflows, triggers, conditions, scheduled jobs, and external service calls.
5. Identify access control: roles, ownership rules, field visibility, action permissions, menu visibility, and environment-specific admin rights.
6. Produce an implementation order that starts with schema and permissions, then UI, then workflows, then tests/smoke checks.

## Verification

Check that the app can start, collections migrate cleanly, key pages render, role permissions block forbidden actions, and workflows execute on representative data.
