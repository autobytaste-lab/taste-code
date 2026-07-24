# Google Workspace CLI Plugin

Go implementation of the Google Workspace CLI plugin, using the official `@googleworkspace/cli` (`gws`) package.

## Overview

This plugin provides access to Google Workspace APIs through the TasteCode runtime, including:

- **Google Drive**: List files, upload/download, create folders, search, and manage file permissions
- **Gmail**: List messages, read emails, send emails, search, and manage labels
- **Google Sheets**: Read/write spreadsheets, manage sheets, and perform data operations
- **Google Calendar**: List events, create/update events, manage calendars, and check availability
- **Google Docs**: Read/write documents, manage content, and perform text operations
- **Google Chat**: List spaces, send messages, manage conversations, and interact with Chat bots

## Installation

The Google Workspace CLI plugin requires `npx` (Node.js Package Manager) and the `@googleworkspace/cli` package.

### Automated Installation

Run the install script:

```sh
bash ./clients/flutter/tastecode_ui/macos/Runner/Resources/tastecode-runtime/plugins/google-workspace-cli/install.sh
```

### Manual Installation

1. Install the Google Workspace CLI globally:

```sh
npm install -g @googleworkspace/cli
```

2. Ensure `npx` is available in your PATH.

## Authentication

Before using the plugin, you must authenticate with Google Workspace:

```sh
# Set up OAuth authentication (interactive)
gws auth setup

# Or login with specific scopes
gws auth login -s drive,gmail,sheets,calendar,docs,chat
```

For headless or automated scenarios:

```sh
# Export credentials to file
gws auth export --unmasked > credentials.json

# Use token environment variable
export GOOGLE_WORKSPACE_CLI_TOKEN=<access_token>
export GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE=./credentials.json
```

## Configuration

### Environment Variables

- `GOOGLE_WORKSPACE_CLI_TOKEN`: OAuth access token for authentication
- `GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE`: Path to Google OAuth client credentials JSON file (default: `~/.config/gws/client_secret.json`)

### Recommended Setup

For production use, configure OAuth credentials:

1. Create a Google Cloud Project
2. Enable the Google Workspace APIs you need
3. Create OAuth 2.0 credentials
4. Save the credentials to `~/.config/gws/client_secret.json`

## Usage

Once authenticated and enabled in Tastecode, the plugin exposes MCP tools for:

- `gws_drive_list_files` - List files in Google Drive
- `gws_drive_upload_file` - Upload a file to Google Drive
- `gws_gmail_list_messages` - List Gmail messages
- `gws_gmail_send_message` - Send an email via Gmail
- `gws_sheets_read` - Read data from Google Sheets
- `gws_sheets_write` - Write data to Google Sheets
- `gws_calendar_list_events` - List calendar events
- `gws_calendar_create_event` - Create a calendar event
- `gws_docs_read` - Read a Google Doc
- `gws_docs_write` - Write content to a Google Doc
- `gws_chat_list_spaces` - List Google Chat spaces
- `gws_chat_send_message` - Send a message to a Google Chat space

## Development

To build and test locally:

```sh
# Install dependencies
npm install -g @googleworkspace/cli

# Run authentication setup
gws auth setup

# Test the plugin
npx gws auth status
```

## Resources

- [Google Workspace CLI Documentation](https://github.com/googleworkspace/cli)
- [Google Cloud Console](https://console.cloud.google.com/)
- [Google Workspace APIs](https://developers.google.com/workspace)