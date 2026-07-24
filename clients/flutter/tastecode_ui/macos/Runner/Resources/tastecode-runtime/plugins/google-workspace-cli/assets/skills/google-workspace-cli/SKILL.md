---
name: google-workspace-cli
description: Use when a user asks TasteCode to work with Google Workspace through the bundled gws CLI: Drive file operations, Gmail email management, Sheets data operations, Calendar event management, Docs document editing, and Chat space interactions.
---

# Google Workspace CLI

Use this skill when the user wants TasteCode to use the bundled Google Workspace CLI provider.

The current implementation is a plugin-owned stdio MCP server backed by the `@googleworkspace/cli` (`gws`) package. It provides access to Google Workspace APIs including Drive, Gmail, Sheets, Calendar, Docs, and Chat.

## Server Discovery

Call Google Workspace through the generic `mcp` runtime tool.

Preferred server name:

```json
{"server":"tastecode-plugin-google-workspace-cli-google-workspace","tool":"gws_auth_status","arguments":{}}
```

If that server is not found, discover tools first:

```json
{"tool":"__list_tools"}
```

Then use the exact server name shown for Google Workspace. Do not guess short server names unless discovery shows them.

## First Check

Always check authentication status before calling Google Workspace API tools:

```json
{"server":"tastecode-plugin-google-workspace-cli-google-workspace","tool":"gws_auth_status","arguments":{}}
```

Authenticated status includes fields like:

- `authenticated`
- `email`
- `scopes`
- `expiry`
- `token_valid`

If `authenticated` is false, either guide the user through the Plugins page OAuth flow or use the gws auth tools to authenticate.

## Authentication

Before using any Google Workspace tools, ensure authentication is set up:

1. Run `gws auth setup` interactively, or
2. Set the `GOOGLE_WORKSPACE_CLI_TOKEN` environment variable with a valid access token
3. Configure `GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE` pointing to your OAuth credentials JSON file

For scoped authentication:

```sh
gws auth login -s drive,gmail,sheets,calendar,docs,chat
```

## Tool Categories

### Drive (`drive` toolset)

- List files and folders
- Upload and download files
- Create and manage folders
- Search files
- Manage file permissions

### Gmail (`gmail` toolset)

- List messages
- Read email content
- Send emails
- Search messages
- Manage labels

### Sheets (`sheets` toolset)

- Read spreadsheet data
- Write spreadsheet data
- Manage sheets and ranges
- Perform data operations

### Calendar (`calendar` toolset)

- List calendar events
- Create and update events
- Manage calendars
- Check availability

### Docs (`docs` toolset)

- Read document content
- Write and edit documents
- Manage document structure
- Perform text operations

### Chat (`chat` toolset)

- List spaces
- Send messages to spaces
- Manage conversations
- Interact with Chat bots

## Common Patterns

### Drive File Operations

```json
{"server":"tastecode-plugin-google-workspace-cli-google-workspace","tool":"gws_drive_list_files","arguments":{"pageSize":10}}
```

### Gmail Message Operations

```json
{"server":"tastecode-plugin-google-workspace-cli-google-workspace","tool":"gws_gmail_list_messages","arguments":{"maxResults":10}}
```

### Calendar Event Operations

```json
{"server":"tastecode-plugin-google-workspace-cli-google-workspace","tool":"gws_calendar_list_events","arguments":{"timeMin":"2024-01-01T00:00:00Z","maxResults":10}}
```

### Sheets Data Operations

```json
{"server":"tastecode-plugin-google-workspace-cli-google-workspace","tool":"gws_sheets_read","arguments":{"spreadsheetId":"...","range":"Sheet1!A1:Z100"}}
```

### Docs Content Operations

```json
{"server":"tastecode-plugin-google-workspace-cli-google-workspace","tool":"gws_docs_read","arguments":{"documentId":"..."}}
```

### Chat Message Operations

```json
{"server":"tastecode-plugin-google-workspace-cli-google-workspace","tool":"gws_chat_send_message","arguments":{"space":"...","message":"..."}}
```

## Error Handling

If authentication errors occur:

1. Check `gws_auth_status` to verify token validity
2. Run `gws auth setup` or `gws auth login` to refresh authentication
3. Ensure `GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE` points to valid OAuth credentials
4. Verify the required scopes are granted

If permission errors occur:

1. Verify the authenticated account has access to the resource
2. Check that required scopes include the needed permissions
3. Request additional scopes if necessary

## Resources

- [Google Workspace CLI Documentation](https://github.com/googleworkspace/cli)
- [Google Cloud Console](https://console.cloud.google.com/)
- [Google Workspace APIs](https://developers.google.com/workspace)
