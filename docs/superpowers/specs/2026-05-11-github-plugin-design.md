# GitHub Plugin Design

## Purpose

Add a bundled TasteCode GitHub plugin that exposes native, agent-callable GitHub collaboration tools and a visible GitHub workflow entry in the right sidebar. The first implementation targets GitHub.com, uses direct GitHub REST API calls, authenticates with OAuth through a local callback flow, and provides an end-to-end issue and pull request collaboration MVP.

The design should let the plugin grow toward broad coverage of GitHub's official MCP server capabilities over time, without proxying or running `github/github-mcp-server` in the MVP.

## Context

TasteCode already supports bundled plugins under `go/plugins`, loaded from `plugin.json` manifests. Existing examples include `video`, `voice`, and `AutoByTaste`. These plugins expose action-oriented tools through Python scripts and can declare host-rendered right-sidebar tabs using the `workflowPanel` renderer.

The Go runtime adapts manifest tools into agent-visible tools through `go/internal/runtime/plugin_tools.go`, while plugin execution in `go/internal/plugin/plugin.go` passes JSON input through stdin and environment variables. This makes a bundled Python tool the lowest-risk implementation path for the first GitHub plugin.

TasteCode also contains MCP internals, but this MVP deliberately avoids proxying the official GitHub MCP server. The official server remains a reference for future capability coverage and naming ideas, not a runtime dependency.

## Goals

- Add `go/plugins/github` as a default-enabled bundled plugin.
- Expose one native `github` tool with an action-based JSON schema.
- Implement GitHub.com OAuth login through a localhost callback flow.
- Store OAuth tokens outside repository-controlled files.
- Call GitHub REST APIs directly from the plugin tool.
- Support a focused read/write collaboration workflow for repositories, issues, and pull requests.
- Add a manifest-driven GitHub right-sidebar workflow panel entry.
- Keep the interface expandable toward broader official GitHub MCP feature parity.

## Non-goals

- GitHub Enterprise Server or Enterprise Cloud support.
- Running, embedding, or proxying `github/github-mcp-server`.
- Full official GitHub MCP tool parity in the first version.
- GitHub Actions, releases, security alerts, Dependabot, projects, discussions, notifications, or Copilot-specific APIs.
- A custom Flutter GitHub panel with structured forms.
- Plugin-level dry-run or `confirm` gates for remote write operations.

## Architecture

The MVP adds a bundled plugin with this structure:

```text
go/plugins/github/
  plugin.json
  README.md
  tools/
    github.py
    github_test.py
  assets/
    commands/
      github.md
    workflows/
      collaboration.md
    references/
      github-api-reference.md
```

`plugin.json` declares plugin metadata, the `github` tool, its JSON input schema, and a right-sidebar tab. `github.py` is the single command entry point. It reads JSON input from stdin or `TASTECODE_TOOL_INPUT`, dispatches by `action`, performs OAuth or GitHub REST API work, and prints a concise JSON/text result to stdout.

The plugin does not require Go runtime changes for its first version unless manifest validation or UI discovery tests need expected data updates.

## Plugin Manifest

The manifest should use these core fields:

- `name`: `github`
- `version`: `0.1.0`
- `description`: native GitHub collaboration workflows for repositories, issues, and pull requests
- `defaultEnabled`: `true`
- `permissions`: `["read", "write"]`
- one tool named `github`
- `requiredPermission`: `workspace-write`

The tool uses `workspace-write` because it can mutate remote GitHub state even when it does not write local workspace files. TasteCode's existing permission and approval model remains the safety gate for write operations.

## Tool Interface

The `github` tool accepts an object with an `action` field and action-specific arguments. The initial action enum is:

### Auth actions

- `auth_login`
- `auth_status`
- `auth_logout`

### Account and repository read actions

- `me`
- `search_repositories`
- `search_code`
- `get_file`
- `list_issues`
- `list_pull_requests`

### Collaboration write actions

- `create_issue`
- `update_issue`
- `comment_issue`
- `comment_pull_request`
- `review_pull_request`

Shared schema fields include:

- `owner`
- `repo`
- `query`
- `path`
- `ref`
- `issue_number`
- `pull_number`
- `title`
- `body`
- `state`
- `labels`
- `assignees`
- `review_event`
- `comments`
- `page`
- `per_page`
- `raw`

Results are concise by default. The plugin should summarize GitHub responses into stable, agent-friendly output rather than dumping large raw API payloads. Where useful, `raw: true` can return less-trimmed response data for debugging or advanced workflows.

## OAuth Flow

The MVP supports GitHub.com OAuth through a local callback flow.

1. A user or agent calls `github` with `action: "auth_login"`.
2. `github.py` starts a short-lived localhost HTTP callback server on an available port.
3. The plugin generates a GitHub authorization URL with `client_id`, localhost `redirect_uri`, `state`, and requested scopes.
4. The plugin opens the authorization URL in the browser when possible and also returns the URL in the tool output.
5. GitHub redirects to the local callback with `code` and `state`.
6. The plugin verifies the state value before exchanging the code.
7. The plugin exchanges the code for an access token.
8. Token metadata is saved under a TasteCode-local state directory outside the repository.
9. `auth_status` uses the token to report the authenticated GitHub login.
10. `auth_logout` deletes the stored token state.

OAuth app configuration is read from environment or TasteCode-local config:

- `GITHUB_OAUTH_CLIENT_ID`
- `GITHUB_OAUTH_CLIENT_SECRET`
- optional callback bind host/port configuration if needed later

Initial scopes are:

- `repo` for private repository access and issue/PR collaboration
- `read:user` for profile lookup

The MVP omits `user:email` because email display is not required.

Token storage requirements:

- Store tokens outside source-controlled project files.
- Prefer a TasteCode state directory such as `$TASTECODE_HOME/github` when available, falling back to a user config/state directory.
- Create token files with restrictive permissions where supported.
- Never print access tokens in stdout, stderr, logs, or errors.

OAuth errors must be explicit: missing client configuration, browser open failure, callback timeout, denied access, state mismatch, token exchange failure, and token validation failure should each produce actionable messages.

## GitHub API Behavior

All GitHub API calls target `https://api.github.com` in the MVP.

For each non-auth action, the tool:

1. Loads the stored OAuth token.
2. Validates required fields for the selected action.
3. Calls the GitHub REST API with an authenticated request.
4. Applies `page` and `per_page` when supported.
5. Normalizes successful responses.
6. Reports failures with HTTP status, GitHub API message, and documentation URL when provided.

Initial endpoint mapping:

| Action | REST endpoint |
| --- | --- |
| `me` | `GET /user` |
| `search_repositories` | `GET /search/repositories?q=...` |
| `search_code` | `GET /search/code?q=...` |
| `get_file` | `GET /repos/{owner}/{repo}/contents/{path}?ref=...` |
| `list_issues` | `GET /repos/{owner}/{repo}/issues` |
| `list_pull_requests` | `GET /repos/{owner}/{repo}/pulls` |
| `create_issue` | `POST /repos/{owner}/{repo}/issues` |
| `update_issue` | `PATCH /repos/{owner}/{repo}/issues/{issue_number}` |
| `comment_issue` | `POST /repos/{owner}/{repo}/issues/{issue_number}/comments` |
| `comment_pull_request` | `POST /repos/{owner}/{repo}/issues/{pull_number}/comments` |
| `review_pull_request` | `POST /repos/{owner}/{repo}/pulls/{pull_number}/reviews` |

`list_issues` should filter out pull requests from the issues API response by default, because GitHub returns pull requests from the issues endpoint. `list_pull_requests` handles PR listing explicitly.

`get_file` should decode text file contents when GitHub returns base64 content. Binary or oversized content should be summarized rather than dumped in full.

Write actions do not add a plugin-specific dry-run or `confirm` parameter. The plugin still rejects missing or malformed required fields to avoid ambiguous writes.

## Right Sidebar Workflow

The plugin adds a right-sidebar tab through `plugin.json` using the existing `workflowPanel` renderer.

Tab properties:

- `id`: `github`
- `title`: `GitHub`
- `icon`: `code`
- `renderer`: `workflowPanel`
- `tool`: `github`
- `inputLabel`: `GitHub objective`
- `inputHint`: `Example: find open bugs in owner/repo and draft a triage comment`
- `defaultOpen`: `true`

Initial actions:

- Login → `auth_login`
- Status → `auth_status`
- Search → prompt-driven `search_repositories` or `search_code`
- Issues → prompt-driven issue listing/creation/commenting
- Pull Requests → prompt-driven PR listing/commenting/reviewing

The sidebar is a workflow entry point, not a full GitHub client. A later phase can add a custom Flutter panel with structured fields and operation history.

## Error Handling

The plugin should return clear user-facing errors for:

- Missing or invalid JSON input.
- Unknown actions.
- Missing required fields for an action.
- Missing OAuth client configuration.
- Not authenticated.
- OAuth callback timeout, denial, or state mismatch.
- Token exchange or token validation failure.
- GitHub API validation errors.
- Rate limiting and abuse detection responses.
- Permission or scope failures.
- Unsupported binary file content.

GitHub API errors should include:

- HTTP status code.
- GitHub `message` value.
- `documentation_url` when present.
- Rate-limit reset detail when available in headers.

## Testing Strategy

Tests should avoid live GitHub access.

Python tests should cover:

- action dispatch and argument validation
- OAuth authorization URL generation
- OAuth state verification
- mocked token exchange
- token storage in a temporary state directory
- authenticated request construction
- response normalization for each read action
- write action payload construction
- GitHub API error formatting
- file content decoding and binary fallback behavior

Repository tests should cover:

- `go/plugins/github/plugin.json` is valid JSON
- manifest schema fields match existing plugin loader expectations
- no token files are created under the repository

Go or Flutter tests should only be changed if introducing the plugin affects existing expectations around bundled plugin discovery or sidebar tabs.

## Acceptance Criteria

The MVP is complete when:

- TasteCode discovers a default-enabled bundled `github` plugin.
- The agent-visible `github` tool appears with the expected action schema.
- `auth_login`, `auth_status`, and `auth_logout` work through a local callback OAuth flow with mocked tests.
- Auth tokens are stored outside repository-controlled files and are never printed.
- The read actions can be tested with mocked GitHub API responses.
- The write actions construct correct requests and normalize responses in mocked tests.
- The GitHub right-sidebar tab appears through the existing manifest UI system.
- Errors are actionable and include GitHub status/message/documentation details when available.

## Future Expansion

After the MVP, the plugin can expand in these directions:

- GitHub Enterprise host configuration.
- More official GitHub MCP-equivalent tools.
- Dynamic tool grouping inspired by official MCP toolsets.
- GraphQL support for richer PR review and project workflows.
- GitHub Actions, releases, security, Dependabot, discussions, projects, and notifications.
- A custom Flutter GitHub panel with structured forms, auth state display, and operation history.
- Optional adapter mode that can compare native tool behavior with `github/github-mcp-server` for parity testing.
