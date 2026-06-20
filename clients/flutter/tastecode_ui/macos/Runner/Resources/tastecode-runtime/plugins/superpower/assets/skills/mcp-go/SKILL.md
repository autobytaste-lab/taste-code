---
name: mcp-go
description: Use when a user provides a GitHub repository URL and wants a local MCP server wrapper built with github.com/mark3labs/mcp-go
---

# MCP-Go

Use this skill when the user provides a GitHub repository URL and asks to bundle, wrap, expose, or adapt that repository as a local Model Context Protocol server using [`github.com/mark3labs/mcp-go`](https://github.com/mark3labs/mcp-go).

This skill is a process guide for the GitHub-repo-to-wrapper workflow. It does not replace `mcp-go-server-builder` for implementation details. Load or apply `mcp-go-server-builder` after the wrapper contract is written and approved enough to implement.

## Scope

Default to a local, read-only MCP wrapper server.

In scope:

- A user-provided GitHub repository URL.
- Local clone and inspection of that repository when tools and network access allow it.
- Safe read-only tools, resources, or prompts backed by evidence in the repository.
- A written MCP wrapper contract before implementation.
- Stdio transport by default for local clients such as TasteCode or Claude Desktop.

Out of scope for the initial wrapper:

- Create, update, delete, deploy, migrate, admin, payment, credential mutation, or arbitrary command execution tools.
- Do not expose generic arbitrary shell, file, HTTP, SQL, or network access tools.
- Guessing capabilities from the repository name, topic, or package name.
- TasteCode plugin packaging unless the user explicitly asks for it.

If the user wants side-effecting tools, pause this workflow and use `brainstorming` to design that separate safety model first.

## Required First Pass

1. Identify the GitHub repository URL and the requested client target.
2. Clone and inspect the repository locally when tools and network access allow it.
3. Inspect README files, documentation, manifests, examples, CLI/API entrypoints, tests, configuration, and authentication patterns.
4. Identify only obvious read-only operations supported by concrete evidence.
5. Write the MCP wrapper contract before implementation.
6. Use `mcp-go-server-builder` for concrete server code, transport, logging, schemas, and verification details.
7. Use `tastecode-plugin-mcp-builder` only if the user also asks for TasteCode plugin/provider packaging.

Central rule: no repo evidence, no MCP tool.

If cloning or local inspection is unavailable, stop and report the blocker with recovery steps. Do not invent tools from README snippets alone when local inspection was possible but failed.

## Choosing Read-Only Capabilities

Prefer capabilities with verbs and behavior like:

- list existing items;
- search indexed or remote data;
- get, inspect, describe, summarize, validate, or read status;
- expose static docs or examples as resources;
- provide reusable analysis prompts that do not execute side effects.

Exclude capabilities with verbs or effects like:

- create, update, patch, delete, remove, destroy;
- run, execute, shell, deploy, publish, release;
- login, rotate, mutate credentials, change permissions;
- migrate, administer, bill, purchase, send, trigger jobs;
- unrestricted file reads, unrestricted HTTP requests, unrestricted SQL, or arbitrary command execution.

If the repository is mostly side-effecting and has no clear read-only surface, tell the user the safe wrapper is blocked and ask whether they want to start a side-effecting MCP design.

## MCP Wrapper Contract

Write this contract before implementation:

```markdown
## GitHub Repo to MCP-Go Wrapper Contract

**Source repo:**
**Local clone path:**
**Inspected commit:**
**Wrapper server name:**
**Go module/package:**
**Transport:** stdio
**Client target:** TasteCode | Claude Desktop | other

### Evidence inspected
- README/docs:
- Manifest/config files:
- CLI/API entrypoints:
- Tests/examples:
- Auth/config references:

### Read-only MCP capabilities
- Tools:
- Resources:
- Prompts:

### Excluded capabilities
- Write/delete/admin operations:
- Ambiguous operations without repo evidence:
- Operations requiring unavailable credentials:

### Security
- Auth/env vars:
- File access:
- Network access:
- Logging destination:
- Timeouts/rate limits:
- Secret redaction rules:

### Operations
- Binary/command:
- Arguments/flags:
- Config files/env:
- Health/readiness:

### Verification
- Unit tests:
- Protocol smoke tests:
- Client config smoke tests:
- Optional live checks:
```

Replace every placeholder with a concrete decision. If a section does not apply, write `None` and explain why.

## Implementation Handoff

After the contract is complete:

- Use `mcp-go-server-builder` for `github.com/mark3labs/mcp-go` APIs, server construction, tool/resource/prompt registration, stdio rules, logging rules, and verification commands.
- Keep stdout reserved for MCP protocol frames. Never write logs, banners, prompts, or progress text to stdout for stdio servers.
- Return user/domain problems as MCP tool error results where appropriate, and reserve process/server errors for infrastructure failures.
- Add tests for schema validation, read-only behavior, redaction, and protocol smoke checks.

For TasteCode packaging, use `tastecode-plugin-mcp-builder` after the MCP server contract exists. Do not turn this skill into a plugin generator.

## Blockers and Recovery

Stop and report the blocker when:

- the GitHub repository URL is missing, invalid, private without access, or unsupported;
- clone or checkout fails;
- the repository has no stable CLI, API, module, package, or documented read-only surface;
- the only obvious operations are write/delete/admin operations;
- required credentials are unknown or unavailable;
- the user requests side effects before a separate safety design exists.

A blocker report should include what was inspected, why the wrapper is blocked, and the next safe recovery step.
