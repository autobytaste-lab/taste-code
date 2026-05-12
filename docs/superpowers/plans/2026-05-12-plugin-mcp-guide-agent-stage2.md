# Plugin MCP Guide Agent Stage 2 Follow-Up

Stage 2 should start after plugin-owned MCP declarations are implemented and tested. It should build on Stage 1's manifest validation, runtime overlay, secret-blocking status, smoke tests, web API, and Flutter status UI.

## Goal

Add a guide-agent workflow that can create or update user-scoped plugin bundles containing `plugin.json` `mcpServers` entries, choosing the right setup path for:

1. known install commands or packages,
2. existing local MCP server projects, and
3. remote MCP server repositories.

## Acceptance Criteria

1. Guide agent can create a user-scoped plugin bundle containing `plugin.json` with valid `mcpServers` declarations.
2. Guide agent can update an existing plugin bundle with an additional `mcpServers` entry without losing existing plugin metadata, tools, UI tabs, or MCP declarations.
3. Inputs supported:
   - package or install command, for example `npx -y @modelcontextprotocol/server-github`,
   - local MCP server project path,
   - remote repository URL.
4. The guide agent chooses the setup path from the input type:
   - known install command/package: records the command/args directly when safe and validates smoke-test requirements,
   - local project: inspects project metadata, detects build/run command, and references the local path without vendoring secrets,
   - remote repo: clones or stages through normal TasteCode tool permission handling, detects build/run command, and records reproducible setup metadata.
5. The guide agent runs install/build/validation commands through normal TasteCode tool permission handling and does not bypass sandbox or approval policies.
6. The generated plugin declares required secrets as secret references only; no secret values are written into `plugin.json`, logs, API responses, or UI DTOs.
7. The guide agent prompts for at least one smoke test per generated MCP server and refuses to mark setup complete without one.
8. The generated plugin is considered successful only when Stage 1 reports all plugin MCP servers as ready and smoke tests passing.
9. Failure states include actionable repair guidance for unsupported transports, missing commands, missing smoke tests, and missing secrets.
10. Stage 2 has its own tests for install-command, local-project, remote-repo, existing-plugin-update, secret-redaction, and validation-failure flows.

## Suggested Implementation Slices

1. Design the guide-agent command/API surface and persistence location for generated user plugin bundles.
2. Add an MCP source analyzer that normalizes install commands, local projects, and remote repositories into a common candidate server spec.
3. Add plugin-bundle writer/update logic with round-trip manifest preservation tests.
4. Add guided secret and smoke-test prompts.
5. Wire validation to Stage 1 plugin MCP status and smoke-test readiness.
6. Add UI affordances for launching guide-agent setup and opening the generated plugin status.

Implementation should get its own full `superpowers:writing-plans` pass before code changes.
