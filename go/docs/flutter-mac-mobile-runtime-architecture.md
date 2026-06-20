# Flutter macOS and Mobile Runtime Architecture

Last updated: 2026-05-11

## Summary

TasteCode uses one Go runtime and multiple Flutter clients. The Go runtime is
the source of truth for sessions, tools, MCP, permissions, files, terminals,
diffs, provider switching, and mobile pairing. The Flutter macOS app and the
mobile app both communicate with that runtime through the same HTTP, SSE, and
WebSocket API exposed by `tastecode web`.

The macOS app is a desktop control and work surface. The mobile app is a remote
client that can pair with a local runtime over LAN, sign in with runtime auth
where available, or use a public/remote runtime URL published through Cloudflare
Tunnel or Tailscale.

## Components

| Component | Location | Responsibility |
| --- | --- | --- |
| Go runtime | `go/cmd/tastecode`, `go/internal/runtime` | Conversation engine, tools, provider calls, permissions, MCP, sessions, file/diff operations. |
| Runtime API | `go/internal/webui` | HTTP API, SSE turn streaming, terminal WebSocket, pairing/auth endpoints, CORS, gateway status, Tailscale/public URL metadata. |
| Flutter macOS app | `clients/flutter/tastecode_ui` | Desktop UI, server control panel, chat workspace, project sidebar, review panel, terminal panel. |
| Flutter mobile app | same Flutter codebase, iOS target | Mobile chat/workspace UI, runtime pairing, token storage, remote runtime access. |
| Launcher | `server.sh` | Starts Go runtime outside the macOS app sandbox, optionally starts Cloudflare Tunnel, launches Flutter macOS app. |
| Cloudflare Tunnel | external `cloudflared` process | Publishes local Go runtime API to an HTTPS public URL for mobile access outside LAN. |
| Tailscale remote access | `tailscale-web.sh`, `go/internal/tailnet`, runtime API routes | Publishes or manages tailnet-reachable runtime access, status, devices, users, auth keys, policy previews, and settings. |
| Gateway auth store | `go/internal/gateway` | Persists paired devices, runtime users, external identities, runtime auth sessions, project state, worker state, AutoByTaste state, and audit events. |
| Cloudflare MCP | remote MCP servers | Agent tool/resource integration, separate from mobile runtime transport. |

## High-Level Flow

```mermaid
flowchart LR
  subgraph Desktop["Developer Mac"]
    SH["server.sh"]
    GO["Go Runtime\n tastecode web"]
    MAC["Flutter macOS App\n Server Control + Workspace UI"]
    CF["cloudflared tunnel"]
  end

  IOS["Flutter iOS App"]
  EDGE["Cloudflare Edge\n HTTPS/WSS"]
  TS["Tailscale Tailnet\n HTTP/WSS"]
  MCP["Remote MCP Servers\n Cloudflare/GitHub/etc"]

  SH --> GO
  SH --> MAC
  SH --> CF
  MAC -->|"HTTP + SSE + WS"| GO
  IOS -->|"LAN HTTP/SSE/WS"| GO
  IOS -->|"Public HTTPS/WSS"| EDGE
  IOS -->|"Tailnet HTTP/WSS"| TS
  EDGE --> CF
  CF --> GO
  TS --> GO
  GO -->|"MCP HTTP/SSE/stdio/ws"| MCP
```

## Runtime API Contract

The Flutter apps use `TasteCodeApi` in
`clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`.

Core endpoints:

| Endpoint | Used By | Purpose |
| --- | --- | --- |
| `GET /api/session` | macOS, mobile | Runtime status, model, provider, permission mode, workspace metadata. |
| `GET /api/pairing` | macOS, mobile | Current pairing code, LAN URLs, optional Cloudflare/Tailscale `publicUrl`. |
| `POST /api/pairing/verify` | mobile | Exchange one-time pairing code for bearer token. |
| `GET /api/auth/providers` | macOS, mobile | Runtime auth provider discovery. |
| `GET /api/auth/me` | macOS, mobile | Current signed-in runtime auth state. |
| `POST /api/auth/tailscale/login` | macOS, mobile | Create a runtime auth session from Tailscale identity metadata. |
| `POST /api/auth/dev/login` | local development | Create a development runtime auth session. |
| `POST /api/auth/logout` | macOS, mobile | Revoke the current runtime auth session. |
| `GET /api/gateway/status` | macOS, mobile | Gateway/auth/project status bootstrap. |
| `GET/POST /api/tailscale/*` | macOS | Tailscale status, devices, users, keys, policy preview, and settings. |
| `GET /api/files` | macOS, mobile | Workspace file tree. |
| `GET /api/diff` | macOS, mobile | Current Git diff summary/content. |
| `POST /api/turn` | macOS, mobile | Submit a chat turn and stream events. |
| `POST /api/turn/stop` | macOS, mobile | Stop active turn. |
| `POST /api/ask/{id}` | macOS, mobile | Resolve permission or `ask_user_question` prompt. |
| `GET/POST /api/terminals` | macOS primarily | Create/list terminal sessions. |
| `WS /api/terminals/{id}/ws` | macOS primarily | Interactive terminal I/O. |
| `GET/POST /api/settings` | macOS | Runtime API and workspace settings. |
| `GET/POST /api/providers/*` | macOS | Provider/model discovery and switching. |

Turn streaming is consumed as typed runtime events by the Flutter conversation
model. Terminal output uses a WebSocket because it is interactive and long-lived.
Tool-call results are represented as structured runtime tool records; shell-like
results are rendered by the Flutter conversation view as terminal transcripts
with command prompts, ANSI-aware spans, and distinct running/no-output states.

## macOS App Architecture

The macOS app is the desktop operator and workspace UI. It is built from the
Flutter app in `clients/flutter/tastecode_ui`.

Main UI areas:

| Area | File | Responsibility |
| --- | --- | --- |
| App shell and state | `lib/main.dart` | Runtime connection, chat state, panels, dialogs. |
| Project/sidebar | `lib/src/components/sidebar.dart` | Projects, settings, plugins, server control entrypoint. |
| Conversation | `lib/src/components/conversation.dart` | Header, chat messages, tool cards, actions. |
| Review panel | `lib/src/components/review_panel.dart` | Diffs, todos, artifacts, review workflow. |
| Terminal panel | `lib/src/components/terminal_panel.dart` | Embedded runtime terminal sessions. |
| Server control | `lib/src/components/server_control.dart` | Runtime health, mobile pairing, URLs, commands, log/script shortcuts. |
| API models | `lib/src/data/runtime_models.dart` | HTTP client, DTOs, parsing, terminal WebSocket client. |

### Server Control

The macOS app is sandboxed, so it does not directly spawn the Go runtime in
production. Server Control intentionally uses Terminal as the process boundary.
It shows copyable commands instead of calling `Process.start("tastecode", ...)`
from the app.

Server Control displays:

- Runtime health: online/offline.
- Tunnel state: local-only or public Cloudflare URL.
- Pairing code and expiry.
- Runtime auth state, provider choices, Tailscale/development login, and logout.
- Runtime URL list: public URL, API base URL, LAN URLs, and tailnet URLs where available.
- Terminal commands:
  - `./server.sh`
  - `./server.sh --tunnel`
  - stop guidance via `Ctrl-C`.
- Script/log shortcuts:
  - `server.sh`
  - `.tastecode/server-control.log`.

## Launcher Architecture

`server.sh` is the production entrypoint for the local macOS control workflow.

Default local mode:

```sh
./server.sh
```

Tunnel mode:

```sh
./server.sh --tunnel
```

Responsibilities:

1. Validate macOS, Flutter, Go, and optionally `cloudflared`.
2. Start `go run ./cmd/tastecode web --host <host> --port <port>` outside the
   Flutter sandbox.
3. Add `--cloudflare-tunnel` when requested.
4. Wait until `GET /api/session` succeeds.
5. In tunnel mode, wait until the log contains a `trycloudflare.com` URL.
6. Launch the Flutter macOS app with:

```sh
flutter run -d macos --dart-define=TASTECODE_API_BASE=http://HOST:PORT
```

Runtime logs are written to:

```sh
.tastecode/server-control.log
```

## Mobile Pairing Architecture

Mobile pairing uses a short-lived code and a bearer token.

```mermaid
sequenceDiagram
  participant Runtime as Go Runtime
  participant Mac as macOS App
  participant Mobile as iOS App

  Mac->>Runtime: GET /api/pairing
  Runtime-->>Mac: code, baseUrl, lanUrls, publicUrl, expiresAt
  Mobile->>Runtime: POST /api/pairing/verify {code}
  Runtime-->>Mobile: pairing token
  Mobile->>Runtime: Authorization: Bearer token
  Runtime-->>Mobile: runtime API responses/streams
```

The Flutter app stores:

| Key | Purpose |
| --- | --- |
| `tastecode.pairedRuntimeUrl` | Last paired runtime base URL. |
| `tastecode.pairedRuntimeToken` | Bearer token returned from pairing verification. |

The mobile app includes `Authorization: Bearer <token>` on normal runtime API
requests after pairing. Terminal WebSockets also pass the authorization header
where supported by the platform.


## Push Notification Beta Path

For the first iPhone TestFlight beta, push notifications use a lightweight
TasteCode relay. The relay is not in the chat/files/diff/tool transport path. It
receives only metadata events from the paired Mac runtime and sends APNs
notifications to the paired iPhone.

Allowed push metadata: event type, runtime/project/session identifiers,
timestamp, generic message, and target id. Disallowed: prompt text, assistant
text, file content, diff content, terminal output, command output, secrets, and
environment values.

## Cloudflare Tunnel Path

For outside-LAN mobile access, the Go runtime is published through Cloudflare
Tunnel.

```mermaid
sequenceDiagram
  participant Mobile as iOS App
  participant CF as Cloudflare Edge
  participant Tunnel as cloudflared
  participant Runtime as Go Runtime

  Mobile->>CF: HTTPS/WSS request
  CF->>Tunnel: tunnel transport
  Tunnel->>Runtime: localhost HTTP/WS
  Runtime-->>Tunnel: response/stream
  Tunnel-->>CF: response/stream
  CF-->>Mobile: HTTPS/WSS response
```

Quick tunnel mode is started with:

```sh
./server.sh --tunnel
```

The runtime advertises the public URL through `/api/pairing.publicUrl`, so the
mobile app can prefer the public URL over LAN URLs.

For named tunnels or custom domains, set:

```sh
TASTECODE_PUBLIC_BASE_URL=https://tastecode.example.com tastecode web --host 0.0.0.0 --port 8765
```

## Security Model

Pairing and authentication are deliberately split:

- `/api/pairing` is open so a client can discover the current code and URLs.
- `/api/pairing/verify` is open but requires the current one-time code.
- Non-pairing `/api/*` requests require `Authorization: Bearer <pairing token>`
  or `Authorization: Bearer <runtime auth token>` when the request arrives
  through Cloudflare/Tailscale/public hosts or when auth is forced.
- `TASTECODE_REQUIRE_PAIRING_AUTH=true` forces this bearer check for all API
  access except pairing, health, gateway status, and auth bootstrap endpoints.

Important trust boundaries:

| Boundary | Protection |
| --- | --- |
| Mobile to runtime | Pairing token or runtime auth session token on non-pairing API calls. |
| Cloudflare/Tailscale public URL to runtime | Bearer token required for `/api/*` except pairing, health, gateway status, and auth bootstrap endpoints. |
| macOS app to local runtime | Localhost/LAN HTTP, usually trusted developer machine. |
| macOS app process control | `server.sh` runs outside app sandbox; app does not own runtime process. |
| MCP tools | Managed by Go runtime MCP manager and permission policy. |

## MCP Relationship

MCP is not the mobile transport. MCP is used by the Go runtime to call external
tool/resource servers such as Cloudflare MCP, GitHub MCP, Railway MCP, or local
stdio MCP servers.

Remote MCP traffic:

```text
Flutter client -> Go runtime -> MCP manager -> remote/local MCP server
```

Mobile runtime traffic:

```text
Flutter mobile -> Go runtime Web API
```

These paths are intentionally separate so mobile clients do not need to know
about individual MCP server credentials or transport details.

## Operational Commands

Start local runtime and macOS app:

```sh
./server.sh
```

Start runtime, Cloudflare Tunnel, and macOS app:

```sh
./server.sh --tunnel
```

Custom host/port:

```sh
./server.sh --host 127.0.0.1 --port 9000
```

Run macOS app against an already-running runtime:

```sh
./server.sh --no-runtime
```

Build release macOS app:

```sh
cd clients/flutter/tastecode_ui
flutter build macos --release
```

## Production Notes

- The Go runtime should remain the only stateful execution engine.
- Flutter clients should stay thin: render state, submit commands, handle pairing
  token storage, and stream events.
- Public mobile access should use HTTPS through Cloudflare Tunnel or a future
  TasteCode gateway.
- Avoid process-launch controls inside the macOS app. The sandbox is expected to
  block arbitrary runtime process management.
- Keep `/api/pairing.publicUrl` as the canonical way for clients to discover a
  public runtime URL.
- For a hosted product, replace quick tunnels with a Cloudflare Worker/API
  gateway plus Durable Object coordination for routing, pairing state, and
  WebSocket fanout.

## Verification

Known production checks:

```sh
go test ./...
cd clients/flutter/tastecode_ui
flutter test
flutter analyze
flutter build macos --release
```
