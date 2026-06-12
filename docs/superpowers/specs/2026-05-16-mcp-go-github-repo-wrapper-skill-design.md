# MCP-Go GitHub Repo Wrapper Skill Design

Date: 2026-05-16

## Goal

Add a new bundled AutoByTaste skill named `mcp-go` that guides agents when a user provides a GitHub URL and asks to create a local MCP server wrapper using `github.com/mark3labs/mcp-go`.

This is a documentation/process skill only. It does not add a new executable tool, scaffold generator, Flutter UI, Go runtime feature, or plugin manifest action.

## Scope

Create one new skill file:

- `go/plugins/AutoByTaste/assets/skills/mcp-go/SKILL.md`

The skill should be discoverable through the existing AutoByTaste skill scanner, which loads bundled skills from `go/plugins/AutoByTaste/assets/skills/*/SKILL.md`.

Out of scope:

- Adding Python builder actions.
- Modifying `go/plugins/AutoByTaste/plugin.json`.
- Generating MCP server code during this change.
- Adding a TasteCode plugin marketplace workflow.
- Exposing write, delete, deploy, admin, or arbitrary shell/file/network operations in the default wrapper design.

## Architecture

The new `mcp-go` skill is a high-discoverability entry point for the specific workflow:

> GitHub repository URL → local read-only MCP wrapper server using `mcp-go`.

It complements, rather than replaces, existing bundled skills:

- `mcp-go-server-builder` remains the implementation reference for concrete `github.com/mark3labs/mcp-go` server patterns, transports, tool/resource/prompt contracts, logging, and verification.
- `tastecode-plugin-mcp-builder` remains the reference when the user also wants TasteCode plugin/provider packaging.
- `brainstorming` remains the required workflow if the user wants to expand beyond safe read-only operations into side-effecting tools.

The `mcp-go` skill should tell agents to load or apply those skills at the appropriate handoff points instead of duplicating all of their content.

## Trigger Behavior

The skill should be used when the user says or implies:

- "Use mcp-go to make this GitHub repo an MCP server."
- "Bundle this GitHub URL as a local MCP server."
- "Create an MCP wrapper for `https://github.com/...`."
- "Expose this repo's CLI/API through MCP in Go."

The frontmatter description must be trigger-focused and specific to this scenario. It should not summarize the whole workflow in the description, because bundled AutoByTaste guidance warns that process summaries in descriptions can cause agents to skip the full skill body.

## Workflow

The skill should guide agents through this workflow:

1. Confirm the target GitHub URL and that the requested output is a local `mcp-go` wrapper server.
2. Clone and inspect the repository locally when tools and network access allow it.
3. Inspect README/docs, manifests, examples, CLI/API entrypoints, tests, configuration, and auth patterns.
4. Select only obvious safe read-only capabilities backed by concrete repo evidence.
5. Write a complete MCP wrapper contract before implementation.
6. Hand off to `mcp-go-server-builder` for code-level implementation guidance.
7. Hand off to `tastecode-plugin-mcp-builder` only if TasteCode packaging is explicitly requested.

The central rule is: no repo evidence, no MCP tool.

## MCP Wrapper Contract

The skill must require a written contract before implementation. The contract should include:

```markdown
## GitHub Repo to MCP-Go Wrapper Contract

**Source repo:** https://github.com/owner/repo
**Local clone path:**
**Wrapper server name:**
**Go module/package:**
**Transport:** stdio
**Client target:** TasteCode | Claude Desktop | other

### Evidence inspected
- README/docs:
- Manifest/config files:
- CLI/API entrypoints:
- Tests/examples:

### Read-only MCP capabilities
- Tools:
- Resources:
- Prompts:

### Excluded capabilities
- Write/delete/admin operations:
- Ambiguous operations without repo evidence:
- Operations requiring credentials not available:

### Security
- Auth/env vars:
- File access:
- Network access:
- Logging destination:
- Timeouts/rate limits:

### Verification
- Unit tests:
- Protocol smoke tests:
- Client config smoke tests:
```

Every placeholder in the contract must be replaced with a concrete decision. If a section does not apply, the contract should say `None` and explain why.

## Safety Rules

The skill should enforce these boundaries:

- Default the initial wrapper to read-only operations only.
- Prefer operations such as list, search, inspect, get, validate, summarize, or read status.
- Exclude create, update, delete, run, deploy, admin, migration, payment, credential mutation, and arbitrary command execution from the initial wrapper.
- Do not expose generic arbitrary shell, file, HTTP, SQL, or network access tools.
- Do not infer capabilities from the repository name alone.
- Do not invent tool names, schemas, auth behavior, or side effects.
- Default to local stdio unless the user clearly asks for HTTP/SSE or another transport.
- Never write logs, banners, or progress output to stdout for stdio servers.
- Never ask the user to paste secrets into a spec or code block; document env vars and redaction rules instead.
- If only unsafe or ambiguous operations are available, stop and ask for a separate design discussion rather than forcing a wrapper.

## Error Handling Guidance

The skill should instruct agents to stop and report exact blockers when:

- the GitHub URL is missing, invalid, or unsupported;
- cloning fails;
- local inspection is unavailable even though the workflow requires it;
- the repository has no clear read-only CLI/API/package surface;
- the repository is primarily write/delete/admin oriented;
- required credentials are unknown;
- the repo lacks stable commands, modules, or docs to support an MCP contract.

Reports should include recovery steps, such as providing a supported URL, granting network access, identifying the intended read-only operation, or approving a new brainstorming cycle for side-effecting tools.

## Testing and Verification

Because this is a skill-only change, verification should focus on skill discovery and content quality:

- The AutoByTaste tool can list/load/search the bundled `mcp-go` skill.
- Frontmatter is valid and includes `name: mcp-go`.
- The description is trigger-focused and does not summarize the workflow.
- The skill content has no unresolved placeholders.
- The safety rules and wrapper contract do not contradict each other.
- Existing AutoByTaste tests continue to pass if run.

## Acceptance Criteria

- `go/plugins/AutoByTaste/assets/skills/mcp-go/SKILL.md` exists.
- The skill name is exactly `mcp-go`.
- The skill is focused on GitHub repo URL to local read-only `mcp-go` wrapper workflows.
- The skill requires local clone and inspection when tools/network allow it.
- The skill requires a written MCP wrapper contract before implementation.
- The skill defaults to safe read-only capabilities only.
- The skill points agents to `mcp-go-server-builder` for implementation details and `tastecode-plugin-mcp-builder` for optional TasteCode packaging.
- No executable tooling or runtime behavior is added by this feature.
