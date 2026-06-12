# MCP Connect Mode Design

## Summary

MCP Connect is a first-class TasteCode composer mode for turning a GitHub repository URL or MCP server documentation URL into a manageable MCP client plugin. In v1, the workflow writes confirmed MCP server configuration to global TasteCode settings, creates a plugin-style MCP client entry, and lets the user connect from Plugins Manager or the right panel.

The feature is not a generic plugin builder. For GitHub URLs, the default intent is to use the existing GitHub MCP integration with the repository as context. For documentation URLs, the default intent is to infer an explicit remote MCP endpoint when the page contains one.

## Goals

- Add an **MCP Connect** mode to the composer mode switcher.
- Convert a submitted URL into a structured MCP client proposal.
- Require one-click confirmation before writing global settings.
- Write MCP server configuration to user/global TasteCode settings.
- Create or update an MCP client plugin entry before connection testing.
- Show the plugin entry in Plugins Manager and the right panel with initial status **Not connected**.
- Let the user click **Connect** to test the server, start OAuth when supported, discover tools/resources, and update status.
- Report missing credentials with exact variable names and no secret leaks.

## Non-goals for v1

- Do not auto-run arbitrary code from GitHub repositories.
- Do not treat a GitHub repository URL as an MCP server repository by default.
- Do not auto-create local stdio MCP configs from documentation pages unless a later design explicitly adds that behavior.
- Do not build a full generated TasteCode plugin bundle per MCP server.
- Do not require a right-panel-only or modal-only setup flow; the composer initiates the workflow and plugin UI manages connection.

## Architecture

MCP Connect has three product boundaries:

1. **Composer mode**
   - Add `TasteCodeUIMode.mcpConnect` to the Flutter UI model.
   - The composer labels itself for MCP setup and transforms submitted input into the deterministic MCP Connect workflow command `/mcp connect "<url>"`.
   - The composer does not infer config or parse docs directly.

2. **Backend MCP Connect workflow**
   - Classifies the URL.
   - Builds a structured proposal with server/plugin name, source URL, detected intent, transport/config preview, auth requirements, and global settings target.
   - Emits a one-click confirmation card before writing global settings.
   - On confirmation, writes or updates the global `mcpServers` config.
   - Creates or updates the MCP client plugin entry with status **Not connected**.

3. **Plugin-backed MCP client registry**
   - Stores plugin-style metadata for generated MCP clients while referencing existing MCP config rather than duplicating secrets.
   - Feeds Plugins Manager and right-panel rendering.
   - Tracks status, source URL, associated `mcpServers` key, transport summary, auth state, last test result, and discovered tool/resource counts.

Connection and testing are user-initiated from the plugin entry or right panel. The Connect action uses existing MCP bootstrap/client/manager behavior where possible.

## User Flow

1. The user selects **MCP Connect** in the composer mode switcher.
2. The composer placeholder asks for a GitHub repository URL or MCP server documentation URL.
3. The user submits a URL.
4. TasteCode classifies the URL and produces a setup proposal.
5. Chat shows a confirmation card with:
   - MCP client/plugin name
   - source URL
   - detected intent
   - global settings target
   - transport/config preview
   - auth requirements
   - primary action: **Add MCP Client** or **Update MCP Client**
6. After confirmation, TasteCode writes/updates global MCP settings.
7. TasteCode creates or updates the MCP client plugin entry with status **Not connected**.
8. The plugin appears in Plugins Manager and the right panel.
9. The user clicks **Connect**.
10. TasteCode tests the server, starts OAuth when supported, reports missing credentials when needed, discovers tools/resources on success, and updates the plugin status.
11. Connected MCP tools/resources become available through the existing MCP runtime bridge.

## URL Inference Rules

### GitHub URLs

For GitHub URLs, MCP Connect defaults to repository-context behavior:

- Do not inspect or execute the repository as an MCP server implementation.
- Ensure the global GitHub MCP server config exists.
- Create a plugin entry such as `GitHub: owner/repo`.
- Store the source repository URL and repo identifier in plugin metadata.
- Associate the plugin with the existing GitHub MCP server key.
- On Connect, validate that the GitHub MCP server can start/connect and credentials are available.
- If credentials are missing, show exact required names such as `GITHUB_PERSONAL_ACCESS_TOKEN` or the configured GitHub MCP credential variable.

### Documentation URLs

For documentation URLs, MCP Connect looks for explicit remote MCP endpoint evidence:

- HTTPS MCP endpoint URL
- transport details such as HTTP, streamable HTTP, or SSE
- OAuth metadata URL or auth requirements
- headers/auth requirements
- existing remote MCP JSON config snippets

If a clear remote endpoint is found, MCP Connect proposes a remote MCP config. If the page only documents local stdio commands such as `npx`, `uvx`, or `docker`, v1 does not auto-add a local MCP config. It reports that the page appears to describe local setup and that v1 only auto-adds remote endpoints from docs.

## Frontend Components

### Workflow mode model

- Add `mcpConnect` to `TasteCodeUIMode`.
- Add label, icon, tooltip, and toggle order support.
- Add helper functions similar to existing AutoByTaste and Plugin MCP prompt helpers, but deterministic for MCP Connect.

### Composer

- Shows MCP Connect-specific placeholder/help text.
- Routes submissions to the MCP Connect workflow command.
- Does not parse config itself.

### Plugins Manager

- Renders MCP client plugin entries alongside existing plugin entries.
- Shows status badges:
  - `Not connected`
  - `Connecting`
  - `Connected`
  - `Needs auth`
  - `Missing credentials`
  - `Failed`
- Shows **Connect** as the primary action when the client is not connected.

### Right panel

For a selected MCP client plugin, show:

- source URL
- detected intent
- associated MCP server key
- transport summary
- auth status
- discovered tools/resources
- last connection/test result
- actions such as **Connect**, and later **Disconnect**, **Retest**, and **Remove**

## Backend Components

### MCP Connect service

Responsibilities:

- URL classification
- documentation fetch/analysis for remote endpoint evidence
- proposal generation
- redacted config preview generation
- confirmation handling
- global settings write/update
- plugin registry creation/update

### MCP client plugin registry

Stores MCP client plugin metadata:

- stable id
- display name
- source URL
- inferred intent
- associated `mcpServers` key
- transport summary
- status
- auth state
- last error
- last test timestamp
- discovered tool count
- discovered resource count

The registry should not duplicate secrets. It references the existing MCP config and only stores safe metadata.

### MCP connection/test action

Given a plugin id or MCP server key:

- Set status to `Connecting`.
- Instantiate or refresh the target MCP client/server from config.
- Start OAuth immediately when supported and required.
- Detect missing credentials and report exact variable names.
- Discover tools/resources on success.
- Update registry status and diagnostic fields.

## Safety and Error Handling

### Confirmation before global writes

No global settings write occurs before the user confirms the proposal. The confirmation card shows the target as global/user TasteCode settings.

### Duplicate clients/configs

If the plugin or MCP server key already exists:

- Update the existing entry instead of creating a duplicate.
- Label the confirmation action **Update MCP Client**.
- If config differs, show a concise redacted summary of changed fields.

### Ambiguous or unsupported URLs

If TasteCode cannot infer a valid proposal:

- Do not write settings.
- Do not create a plugin entry.
- Explain why the URL was unsupported.
- Suggest pasting a page with an explicit remote MCP endpoint or manually configuring `mcpServers`.

### Failed connection tests

If Connect fails:

- Set plugin status to `Failed`.
- Show the endpoint or command attempted with secrets redacted.
- Show the short reason and next action.
- Keep the plugin entry so the user can fix credentials or endpoint issues and retry.

### OAuth issues

If OAuth metadata exists and auth is required:

- Start OAuth automatically during Connect.
- If OAuth cannot complete, set status to `Needs auth` and preserve a retry action.

### Missing credentials

If env placeholders, headers helpers, or known integrations require unavailable credentials:

- Set status to `Missing credentials`.
- List exact missing variable names.
- Never display secret values.

### Runtime reload

After writing global config, plugin visibility should not require a restart. Connection testing should instantiate the target MCP client on demand. If any full runtime reload is required, TasteCode must say so explicitly in the plugin status or chat result.

## Testing Plan

### Backend tests

Cover:

- GitHub repo URL classification into GitHub MCP context proposal.
- Documentation URL classification into remote MCP proposal when explicit endpoint evidence exists.
- Local-only docs or ambiguous URLs producing no auto-add proposal.
- Config proposal fields: transport, URL, auth metadata, server key, and redacted preview.
- GitHub proposal references existing GitHub MCP behavior rather than generating arbitrary repo execution config.
- Confirmation path writes to user/global settings.
- Existing server/plugin update instead of duplication.
- Secrets are not printed or persisted in registry metadata.
- Plugin registry add/update with initial status `Not connected`.
- Connect/test success updates discovered tool/resource counts.
- Missing credentials yields `Missing credentials`.
- OAuth-required config yields `Needs auth` or starts OAuth through the existing path.
- Failed endpoint yields `Failed` with redacted diagnostics.

### Flutter tests

Cover:

- MCP Connect appears in the mode switcher with correct label, icon, and tooltip.
- Composer in MCP Connect mode transforms input into the MCP Connect workflow command.
- Plugins Manager renders MCP client plugin entries and status badges.
- Right panel renders MCP client details and Connect action.
- Connect action calls the appropriate API/client callback.
- Error/status states render without layout overflow.

## Acceptance Criteria

The feature is complete when:

1. The user can select **MCP Connect** mode in the composer.
2. The user can paste a GitHub repo URL and confirm adding a GitHub-context MCP client plugin to global settings.
3. The user can paste a documentation URL with a clear remote MCP endpoint and confirm adding a remote MCP client plugin.
4. The plugin appears in Plugins Manager and the right panel as **Not connected** before testing.
5. The user can click **Connect** from plugin UI.
6. TasteCode tests the server and starts OAuth when supported.
7. Missing credentials are reported with exact env var names and no secret leaks.
8. Connected tools/resources become available through existing MCP runtime bridging.
9. Ambiguous or local-only docs do not write config automatically.
10. Backend and Flutter tests cover the workflow, UI state, registry state, and error states.
