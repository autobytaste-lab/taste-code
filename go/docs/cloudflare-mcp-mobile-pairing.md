# Cloudflare MCP and Mobile Runtime Pairing

Last updated: 2026-05-07

## Summary

TasteCode now treats Cloudflare's managed MCP servers as first-class remote MCP
endpoints. Cloudflare recommends Streamable HTTP at `/mcp`; SSE exists for older
clients, but the default TasteCode integration uses HTTP remote servers.

MCP is for agent tools and resources. It is separate from mobile/runtime pairing:
mobile clients should connect to TasteCode's Web UI/runtime API through
Cloudflare Tunnel, not to Cloudflare MCP.

## Default Cloudflare MCP Servers

New default settings include these Cloudflare MCP entries:

| Server | Transport | URL | Auth |
| --- | --- | --- | --- |
| `cloudflare-docs` | `http` | `https://docs.mcp.cloudflare.com/mcp` | none |
| `cloudflare-bindings` | `http` | `https://bindings.mcp.cloudflare.com/mcp` | `CLOUDFLARE_API_TOKEN` via `headers_helper` |
| `cloudflare-observability` | `http` | `https://observability.mcp.cloudflare.com/mcp` | `CLOUDFLARE_API_TOKEN` via `headers_helper` |

The authenticated defaults use this helper pattern so the token is resolved at
runtime rather than being written directly into settings:

```js
"headers_helper": "printf '{\"Authorization\":\"Bearer %s\"}' \"$CLOUDFLARE_API_TOKEN\""
```

Set the token before starting TasteCode when you want authenticated Cloudflare
MCP tools:

```sh
export CLOUDFLARE_API_TOKEN=...
tastecode doctor
tastecode
```

`tastecode doctor` reports Cloudflare remote servers as `remote http endpoint
...`. If an authenticated Cloudflare server has a `headers_helper` and
`CLOUDFLARE_API_TOKEN` is missing, doctor keeps the server status OK because the
endpoint is configured correctly, but adds a token hint for authenticated tools.
It does not warn about an empty stdio command for these remote servers.

## Adding More Cloudflare MCP Servers

Cloudflare also provides a broad API MCP server and product-specific MCP servers
for Workers builds, browser rendering, Radar, GraphQL, DNS analytics, and other
Cloudflare products. Add additional servers in user or project settings under
`mcpServers`.

API-token example:

```json
{
  "mcpServers": {
    "cloudflare-api": {
      "type": "http",
      "url": "https://mcp.cloudflare.com/mcp",
      "headers_helper": "printf '{\"Authorization\":\"Bearer %s\"}' \"$CLOUDFLARE_API_TOKEN\""
    },
    "cloudflare-browser-rendering": {
      "type": "http",
      "url": "https://browser.mcp.cloudflare.com/mcp",
      "headers_helper": "printf '{\"Authorization\":\"Bearer %s\"}' \"$CLOUDFLARE_API_TOKEN\""
    }
  }
}
```

Static headers also work, but avoid committing secrets to project settings:

```json
{
  "mcpServers": {
    "cloudflare-api": {
      "type": "http",
      "url": "https://mcp.cloudflare.com/mcp",
      "headers": {
        "Authorization": "Bearer YOUR_TOKEN"
      }
    }
  }
}
```

## OAuth for Remote MCP Servers

Remote HTTP/SSE MCP servers can use TasteCode's `mcp_auth` tool when an `oauth`
block is configured. OAuth is useful when you do not want to manage a long-lived
API token directly.

OAuth settings example:

```json
{
  "mcpServers": {
    "cloudflare-api": {
      "type": "http",
      "url": "https://mcp.cloudflare.com/mcp",
      "oauth": {
        "auth_server_metadata_url": "https://mcp.cloudflare.com/.well-known/oauth-authorization-server",
        "callback_port": 8765
      }
    }
  }
}
```

OAuth login flow from an assistant/tool call:

1. Check status:

```json
{"server":"cloudflare-api","action":"status"}
```

2. Begin login:

```json
{"server":"cloudflare-api","action":"begin"}
```

3. Open the returned `authorization_url` and approve access.
4. Copy the returned authorization `code` from the callback URL.
5. Exchange the code:

```json
{"server":"cloudflare-api","action":"exchange","code":"..."}
```

6. Restart or reconnect MCP servers so the saved bearer token is injected into
   remote MCP requests.

`mcp_auth` also accepts `login` as an alias for `begin`, and `clear`/`logout` to
remove stored credentials. Tokens are stored under `$TASTECODE_HOME/mcp_oauth` or
`~/.tastecode/mcp_oauth`.

## Using Cloudflare MCP Tools

Discover tools first:

```json
{"server":"cloudflare-docs","tool":"__list_tools"}
```

Then call a discovered tool through the `mcp` runtime tool:

```json
{
  "server": "cloudflare-docs",
  "tool": "TOOL_NAME_FROM_LIST_TOOLS",
  "arguments": {}
}
```

You can also use MCP resource helpers when a server exposes resources:

```json
{"server":"cloudflare-docs"}
```

```json
{"server":"cloudflare-docs","uri":"RESOURCE_URI"}
```

## Mobile Pairing Through Cloudflare

For iOS/mobile pairing, Cloudflare should expose the existing TasteCode Web
UI/runtime API rather than MCP. MCP is for agent tools; the Flutter app needs the
runtime HTTP/SSE/WebSocket API.

Recommended developer setup with a quick tunnel:

```sh
tastecode web --cloudflare-tunnel
```

This starts `cloudflared tunnel --url http://127.0.0.1:8765`, captures the
generated `https://*.trycloudflare.com` URL, and advertises it from
`/api/pairing` as `publicUrl`.

Named tunnel or custom-domain setup:

1. Start TasteCode on all interfaces:

```sh
TASTECODE_PUBLIC_BASE_URL=https://tastecode.example.com tastecode web --host 0.0.0.0 --port 8765
```

2. Publish `http://localhost:8765` through Cloudflare Tunnel at the same public
   URL.
3. Open the mobile app, choose pair runtime, enter the public Cloudflare URL and
   the pairing code.

When the runtime sees Cloudflare forwarding headers or a configured public URL
host, all non-pairing `/api/*` requests require `Authorization: Bearer <pairing
token>`. `/api/pairing` and `/api/pairing/verify` stay open so the phone can
obtain the token from the one-time pairing code.

Use these environment variables:

| Variable | Purpose |
| --- | --- |
| `TASTECODE_PUBLIC_BASE_URL` | Public HTTPS URL shown to mobile clients, for example a Cloudflare Tunnel hostname. |
| `TASTECODE_CLOUDFLARE_URL` | Alias for `TASTECODE_PUBLIC_BASE_URL`. |
| `TASTECODE_REQUIRE_PAIRING_AUTH=true` | Force pairing-token auth on every `/api/*` request except pairing endpoints, even without Cloudflare headers. |

## Production Direction

For a hosted mobile runtime, use Cloudflare as the edge/gateway and keep the Go
runtime as the execution engine. Cloudflare Durable Objects are a good fit for
pairing/session coordination and WebSocket fanout, while Tunnel is the fastest
path for local desktop runtime pairing.

## Troubleshooting

- Run `tastecode doctor` to verify that default Cloudflare MCP endpoints are
  configured as remote HTTP endpoints.
- Run the MCP tool with `tool: "__list_tools"` before invoking a Cloudflare tool.
- For token-backed servers, make sure `CLOUDFLARE_API_TOKEN` is exported before
  TasteCode starts.
- If OAuth status is `auth_required`, run `mcp_auth` with `action: "begin"` and
  then `action: "exchange"`.
- If mobile pairing works locally but not through Cloudflare, confirm
  `TASTECODE_PUBLIC_BASE_URL` matches the tunnel/custom-domain URL and that the
  app is sending the pairing bearer token on non-pairing API requests.

Sources:

- Cloudflare managed MCP servers: https://developers.cloudflare.com/agents/model-context-protocol/mcp-servers-for-cloudflare/
- Cloudflare MCP transport guidance: https://developers.cloudflare.com/agents/model-context-protocol/transport/
- Cloudflare remote MCP server guide: https://developers.cloudflare.com/agents/guides/remote-mcp-server/
- Cloudflare Tunnel: https://developers.cloudflare.com/tunnel/
- Durable Objects WebSockets: https://developers.cloudflare.com/durable-objects/best-practices/websockets/
