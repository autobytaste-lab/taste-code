# Google Workspace CLI TasteCode Plugin

This bundled plugin integrates [`googleworkspace/cli`](https://github.com/googleworkspace/cli) (`gws`) with TasteCode.

`gws` dynamically reads Google's Discovery Service, so TasteCode can reach the Workspace APIs supported by the upstream CLI without hardcoding every endpoint. Use the `google_workspace_cli` plugin tool with:

- `status` / `doctor` — detect the installed `gws` binary.
- `guide` / `auth` — show install and OAuth setup instructions.
- `help` — run `gws ... --help` for dynamic command discovery.
- `schema` — run `gws schema ...` for request/response schemas.
- `run` — execute an explicit `gws` argv array and capture structured stdout/stderr.

Example input:

```json
{
  "action": "run",
  "args": ["drive", "files", "list", "--params", "{\"pageSize\":5}"],
  "timeout_seconds": 60
}
```

Install `gws` with one of:

```bash
npm install -g @googleworkspace/cli
brew install googleworkspace-cli
cargo install --git https://github.com/googleworkspace/cli --locked
```

Authenticate with:

```bash
gws auth setup
gws auth login -s drive,gmail,sheets,calendar,docs,chat
```

For headless or runtime use, set one of:

- `GOOGLE_WORKSPACE_CLI_TOKEN`
- `GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE`
- `GOOGLE_WORKSPACE_CLI_BIN` / `GWS_BIN` for a non-PATH binary

The plugin intentionally does not declare an MCP server because upstream `gws` currently exposes a CLI command surface, not a stable `gws mcp serve` stdio entry point.
