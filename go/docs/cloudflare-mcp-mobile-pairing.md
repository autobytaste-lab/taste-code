# Cloudflare MCP and Mobile Runtime Pairing

Last updated: 2026-05-07

## Findings

Cloudflare's managed MCP servers are remote MCP endpoints. The current recommended transport is Streamable HTTP at `/mcp`; SSE is deprecated but still available for older clients. The broad Cloudflare API MCP server is `https://mcp.cloudflare.com/mcp` and product-specific servers include Workers bindings, Workers builds, observability, browser rendering, Radar, GraphQL, DNS analytics, and others.

TasteCode already supports remote HTTP MCP servers through `mcpServers`, so Cloudflare MCP can be configured without a new transport layer. OAuth-backed MCP login is not implemented in the Go runtime yet, so automation should use a Cloudflare API token in the `Authorization` header or a `headers_helper`.

Example project or user settings:

```json
{
  "mcpServers": {
    "cloudflare-api": {
      "type": "http",
      "url": "https://mcp.cloudflare.com/mcp",
      "headers_helper": "printf '{\"Authorization\":\"Bearer %s\"}' \"$CLOUDFLARE_API_TOKEN\""
    },
    "cloudflare-docs": {
      "type": "http",
      "url": "https://docs.mcp.cloudflare.com/mcp"
    },
    "cloudflare-bindings": {
      "type": "http",
      "url": "https://bindings.mcp.cloudflare.com/mcp",
      "headers_helper": "printf '{\"Authorization\":\"Bearer %s\"}' \"$CLOUDFLARE_API_TOKEN\""
    }
  }
}
```

## Mobile Pairing Through Cloudflare

For iOS pairing, Cloudflare should expose the existing TasteCode Web UI/runtime API rather than MCP. MCP is for agent tools; the Flutter app needs the runtime HTTP/SSE/WebSocket API.

Recommended developer setup:

1. Start TasteCode on all interfaces:

```sh
TASTECODE_PUBLIC_BASE_URL=https://tastecode.example.com tastecode web --host 0.0.0.0 --port 8765
```

2. Publish `http://localhost:8765` through Cloudflare Tunnel at the same public URL.

3. Open the iOS app, choose pair runtime, enter the public Cloudflare URL and the pairing code.

When the runtime sees Cloudflare forwarding headers or a configured public URL host, all non-pairing `/api/*` requests require `Authorization: Bearer <pairing token>`. `/api/pairing` and `/api/pairing/verify` stay open so the phone can obtain the token from the one-time pairing code.

Use these environment variables:

| Variable | Purpose |
| --- | --- |
| `TASTECODE_PUBLIC_BASE_URL` | Public HTTPS URL shown to mobile clients, for example a Cloudflare Tunnel hostname. |
| `TASTECODE_CLOUDFLARE_URL` | Alias for `TASTECODE_PUBLIC_BASE_URL`. |
| `TASTECODE_REQUIRE_PAIRING_AUTH=true` | Force pairing-token auth on every `/api/*` request except pairing endpoints, even without Cloudflare headers. |

## Production Direction

For a hosted mobile runtime, use Cloudflare as the edge/gateway and keep the Go runtime as the execution engine. Cloudflare Durable Objects are a good fit for pairing/session coordination and WebSocket fanout, while Tunnel is the fastest path for local desktop runtime pairing.

Sources:

- Cloudflare managed MCP servers: https://developers.cloudflare.com/agents/model-context-protocol/mcp-servers-for-cloudflare/
- Cloudflare MCP transport guidance: https://developers.cloudflare.com/agents/model-context-protocol/transport/
- Cloudflare remote MCP server guide: https://developers.cloudflare.com/agents/guides/remote-mcp-server/
- Cloudflare Tunnel: https://developers.cloudflare.com/tunnel/
- Durable Objects WebSockets: https://developers.cloudflare.com/durable-objects/best-practices/websockets/
