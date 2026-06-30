---
name: nocobase-workflows
description: Design and implement NocoBase workflows, approvals, notifications, scheduled jobs, and integration automation.
---
# NocoBase Workflows

Use this skill when the NocoBase project needs automation.

## Workflow design

1. Define trigger: collection event, manual action, schedule, webhook, or integration event.
2. Define guard conditions and idempotency behavior.
3. Define actions: update records, create records, call services, notify users, start approvals, or enqueue jobs.
4. Define failure handling: retries, dead-letter behavior, admin visibility, and audit records.
5. Define verification cases for success, blocked condition, retry/failure, and permissions.

## Output

Return workflow diagrams in text, trigger/action configuration, custom plugin hooks if needed, and smoke-test scenarios.
