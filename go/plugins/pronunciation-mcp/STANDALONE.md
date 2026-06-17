# Pronunciation MCP Standalone Bundle

This folder can run the pronunciation MCP plugin outside the TasteCode repository on macOS.

## Host prerequisites

Install these before setup:

- Python 3
- pip for Python 3 (`python3 -m pip --version`)
- ffmpeg
- Node.js
- npm

The package includes the Python virtualenv used by the local FastAPI API and the UI `node_modules` dependency tree. It does not include a Python runtime, Node.js runtime, or `ffmpeg`; those still come from the host OS.

## Included components

- `bin/pronunciation-mcp` or `bin/pronunciation-mcp-linux`: Go MCP server.
- `python/pronunciation_api`: local FastAPI model service.
- `python/.venv`: bundled Python API dependency environment (optional).
- `models/`: bundled local model assets.
- `ui/`: editable browser test UI source and optional built `dist` assets.
- `ui/node_modules`: bundled UI dependency tree (optional).
- `scripts/`: setup, run, verification, and UI helper scripts.
- `plugin.json`: MCP server manifest.
- `start.sh`: unified launcher for the bundle.
- `STANDALONE_MANIFEST.json`: bundle metadata.

## Setup

From the bundle root:

```bash
scripts/verify.sh
```

If verification passes, start the local API:

```bash
./start.sh
```

`start.sh` checks prerequisites, starts the Python FastAPI model service and the Go MCP/HTTP proxy. Press Ctrl-C to stop all services.

## Start the local API

```bash
scripts/start_standalone.sh
```

The launcher validates the bundle, checks prerequisites, and starts the FastAPI API at:

```text
http://127.0.0.1:18765
```

Health check:

```bash
curl http://127.0.0.1:18765/health
```

## MCP client command

Configure an MCP client to launch this command over stdio:

```text
/path/to/pronunciation-mcp-standalone/bin/pronunciation-mcp
```

Default model endpoint:

```text
PRONUNCIATION_MODEL_URL=http://127.0.0.1:18765/transcribe
```


## Host as an independent HTTP service

The standalone Go binary can also run as a long-lived HTTP service for non-MCP clients. Start the local model API first, then start the Go host service:

```bash
# Terminal 1: model endpoint used by pronunciation checks
./start.sh api

# Terminal 2: hostable pronunciation service
export PRONUNCIATION_AUTH_USERNAME=teacher
export PRONUNCIATION_AUTH_PASSWORD_SHA256="$(printf '%s' 'change-me' | shasum -a 256 | awk '{print $1}')"
PRONUNCIATION_HTTP_HOST=127.0.0.1 PRONUNCIATION_HTTP_PORT=18766 ./start.sh proxy
```

Endpoints:

- `GET /` — authenticated browser UI when built assets are available under `ui/dist`.
- `GET /health` — unauthenticated lightweight liveness check with no model/runtime details.
- `GET /status` — authenticated redacted service status; does not expose model names, endpoint URLs, filesystem paths, tokens, or runtime internals.
- `POST /check` — authenticated JSON wrapper around `pronunciation_check`; returns assessment feedback without model/raw provider metadata.
- `POST /v1/learning/pronunciation/check` — authenticated multipart upload endpoint used by the browser UI.
- `POST /v1/learning/speaking/check` — authenticated multipart upload endpoint used by the browser UI.

`/`, `/status`, `/check`, and the `/v1/learning/*` upload endpoints require HTTP Basic auth. Configure `PRONUNCIATION_AUTH_USERNAME` and `PRONUNCIATION_AUTH_PASSWORD_SHA256` before starting HTTP mode. Store only the SHA-256 password hash, not the plaintext password.

Security defaults for hosted mode:

- The service binds to `127.0.0.1` unless you explicitly set `PRONUNCIATION_HTTP_HOST=0.0.0.0`.
- HTTP mode refuses `audio_path` by default, so remote callers cannot make the server read arbitrary local files. Use uploaded audio bytes/multipart audio instead.
- Responses include browser hardening headers: CSP, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, no-referrer, and restrictive permissions policy.
- CORS is denied unless you set `PRONUNCIATION_HTTP_ALLOWED_ORIGINS` to the exact trusted origin list, for example `https://pronunciation.example.com`.
- `/health` intentionally reveals only `status: ok`.

For internet hosting, put the service behind a TLS reverse proxy such as Caddy, nginx, or a cloud load balancer. Do not expose the Python model API port. Expose only the Go service port. Use a long random password and keep firewall rules narrow.

### Recommended secure production shape

```text
Internet
  -> HTTPS reverse proxy, e.g. Caddy, nginx, or cloud load balancer
  -> 127.0.0.1:18766 Go pronunciation HTTP/UI service
  -> 127.0.0.1:18765 internal Python/FastAPI model API
```

Production rules:

- Expose only the HTTPS reverse proxy to the internet, usually port `443`.
- Keep the Go HTTP/UI service bound to `127.0.0.1:18766` unless a container/network boundary requires otherwise.
- Keep the Python model API bound to `127.0.0.1:18765`; never publish it directly.
- Set `PRONUNCIATION_HTTP_REQUIRE_HTTPS=1` when traffic reaches the Go service through HTTPS.
- Set `PRONUNCIATION_HTTP_ALLOWED_ORIGINS` to the exact public origin, for example `https://pronunciation.example.com`.
- Use HTTP Basic auth with a long random password and store only `PRONUNCIATION_AUTH_PASSWORD_SHA256`.
- Firewall or security-group rules should block direct external access to ports `18765` and `18766`.

Example Caddy reverse proxy:

```caddyfile
pronunciation.example.com {
  reverse_proxy 127.0.0.1:18766
}
```

Then start the Go service locally behind the proxy:

```bash
export PRONUNCIATION_AUTH_USERNAME=teacher
export PRONUNCIATION_AUTH_PASSWORD_SHA256="$(printf '%s' 'use-a-long-random-password' | shasum -a 256 | awk '{print $1}')"
export PRONUNCIATION_HTTP_HOST=127.0.0.1
export PRONUNCIATION_HTTP_PORT=18766
export PRONUNCIATION_HTTP_REQUIRE_HTTPS=1
export PRONUNCIATION_HTTP_ALLOWED_ORIGINS=https://pronunciation.example.com
./start.sh proxy
```

Only set `PRONUNCIATION_HTTP_HOST=0.0.0.0` when a firewall or container port mapping limits who can reach it.

Example:

```bash
curl http://127.0.0.1:18766/health

curl -u teacher:change-me -s http://127.0.0.1:18766/status | python3 -m json.tool

curl -u teacher:change-me -s http://127.0.0.1:18766/check   -H 'Content-Type: application/json'   -d '{
    "audio_base64":"BASE64_AUDIO_BYTES",
    "content_type":"audio/wav",
    "expected_text":"hello taste code"
  }' | python3 -m json.tool
```

`bin/pronunciation-mcp` still defaults to stdio MCP mode. HTTP mode is opt-in via `bin/pronunciation-mcp serve`, `bin/pronunciation-mcp http`, or `PRONUNCIATION_MCP_TRANSPORT=http`.

## Run all-in-one Docker container

The pronunciation MCP can also run as one Docker container. The image contains:

- The Go HTTP pronunciation service.
- The local Python/FastAPI model API.
- `ffmpeg`.
- Bundled model assets from `go/plugins/pronunciation-mcp/models`.
- Built UI assets under `ui/dist` for packaging completeness.

Build from the repository root so the Dockerfile can compile the Go module and copy the plugin assets:

```bash
./deploy.sh build pronunciation-mcp:local
```

Or directly with Docker:

```bash
docker build -f go/plugins/pronunciation-mcp/Dockerfile -t pronunciation-mcp:local .
```

If you have a pre-built release bundle, build from inside it:

```bash
cd /path/to/release-bundle
docker build -t pronunciation-mcp:release .
```

Run the all-in-one service:

```bash
PASS='change-me'
HASH="$(printf '%s' "$PASS" | shasum -a 256 | awk '{print $1}')"

docker run --rm \
  -p 18766:18766 \
  -e PRONUNCIATION_AUTH_USERNAME=teacher \
  -e PRONUNCIATION_AUTH_PASSWORD_SHA256="$HASH" \
  pronunciation-mcp:local
```

On Linux, `sha256sum` is also fine:

```bash
HASH="$(printf '%s' 'change-me' | sha256sum | awk '{print $1}')"
```

Container endpoints:

- `GET http://127.0.0.1:18766/health` — unauthenticated liveness check.
- `GET http://127.0.0.1:18766/status` — authenticated redacted service status.
- `POST http://127.0.0.1:18766/check` — authenticated pronunciation check.

Example:

```bash
curl http://127.0.0.1:18766/health
curl -u teacher:change-me http://127.0.0.1:18766/status
```

The container starts the internal FastAPI model API on `127.0.0.1:18765` inside the container and exposes only the Go HTTP service on port `18766` by default. Override `PRONUNCIATION_HTTP_PORT`, `PRONUNCIATION_API_PORT`, or `PRONUNCIATION_MODEL_URL` only when you need a custom topology.

### Secure Docker hosting with Cloudflare Tunnel

For a public Docker deployment without opening inbound ports on the host, run the pronunciation container beside `cloudflared` on a private Docker network. Cloudflare terminates HTTPS and forwards traffic through the outbound tunnel to the Go HTTP/UI service. The Python model API remains private inside the pronunciation container.

```text
Browser
  -> Cloudflare HTTPS + Access/WAF, optional but recommended
  -> Cloudflare Tunnel outbound connection
  -> Docker private network
  -> pronunciation:18766 Go HTTP/UI service
  -> 127.0.0.1:18765 internal Python/FastAPI model API inside pronunciation container
```

Security properties:

- No host port publishing is required for the pronunciation service.
- The compose file uses `expose: 18766`, not `ports:`, so Docker does not bind `18766` on the host.
- The Python model API stays on `127.0.0.1:18765` inside the pronunciation container.
- Keep application Basic auth enabled even when Cloudflare Access is enabled; this provides defense in depth.
- Set Cloudflare Access, WAF, or Zero Trust policies on the public hostname when possible.

Build the local image first:

```bash
docker build -f Dockerfile -t pronunciation-mcp:local .
```

Create `config.json` next to `docker-compose.cloudflare-tunnel.yml`:

```json
{
  "auth": {
    "username": "teacher",
    "password_sha256": "$(printf '%s' \"$PASS\" | shasum -a 256 | awk '{print $1}')"
  },
  "http": {
    "allowed_origins": ["https://pronunciation.example.com"]
  },
  "server": {
    "hf_api_token": "cloudflare-tunnel-token"
  }
}
```

Or use environment variables (which override config.json):

```bash
PASS='use-a-long-random-password'
export PRONUNCIATION_AUTH_USERNAME=teacher
export PRONUNCIATION_AUTH_PASSWORD_SHA256=$(printf '%s' "$PASS" | shasum -a 256 | awk '{print $1}')
export PRONUNCIATION_HTTP_ALLOWED_ORIGINS=https://pronunciation.example.com
export CLOUDFLARE_TUNNEL_TOKEN=replace-with-cloudflare-tunnel-token
```

On Linux, `sha256sum` is also fine:

```bash
PRONUNCIATION_AUTH_PASSWORD_SHA256=$(printf '%s' "$PASS" | sha256sum | awk '{print $1}')
```

In Cloudflare Zero Trust, configure the tunnel public hostname to route to this private service URL:

```text
http://pronunciation:18766
```

Start both containers:

```bash
docker compose -f docker-compose.cloudflare-tunnel.yml up -d
```

Check status:

```bash
docker compose -f docker-compose.cloudflare-tunnel.yml ps
docker compose -f docker-compose.cloudflare-tunnel.yml logs -f cloudflared
```

Do not add `ports: ["18766:18766"]` for the Cloudflare Tunnel deployment unless you also restrict it with host firewall rules. The tunnel only needs outbound network access.

## Browser UI

If the bundle includes the UI dependencies, start the Vite dev server:

```bash
./start.sh ui
```

Or manually:

```bash
cd ui && npm run dev -- --host 127.0.0.1
```

The UI uses the local API URL:

```text
http://127.0.0.1:18765
```

Override with:

```bash
VITE_PRONUNCIATION_API_URL=http://127.0.0.1:18765 cd ui && npm run dev -- --host 127.0.0.1
```

## Local-only inference

The core pronunciation flow is local:

1. MCP client calls `pronunciation_check`.
2. `bin/pronunciation-mcp` sends audio bytes to `http://127.0.0.1:18765/transcribe`.
3. The Python API loads bundled models from `models/`.
4. The MCP server returns transcript scoring and feedback.

No hosted third-party inference is required for the core pronunciation flow.

## Optional LLM and TTS services

The bundle includes optional LLM, VLM, and TTS model directories when they were present at packaging time. The v1 launcher does not start separate OpenAI-compatible chat or TTS servers.

Default local endpoint expectations:

- Chat/LLM: `http://127.0.0.1:1234`
- TTS: `http://127.0.0.1:8000`

Start compatible local services separately if you need routes that depend on those endpoints. Routes with deterministic fallback behavior continue to use the fallback when the optional service is unavailable.

## Troubleshooting

### Missing Python virtualenv

Run:

```bash
python3 -m venv python/.venv
python/.venv/bin/pip install -r python/requirements.txt
```

### Missing required model directory

Recreate the standalone bundle from a source plugin that already has model assets under `models/`.

### FastAPI health check fails

Check whether port `18765` is already in use:

```bash
lsof -nP -iTCP:18765 -sTCP:LISTEN
```

Stop the conflicting process or set `PRONUNCIATION_API_PORT` consistently in `config.json` and MCP configuration.

### UI setup fails

Check Node and npm:

```bash
node --version
npm --version
```

Then rerun in the bundle root:

```bash
cd ui && npm install && npm run build
```

### Optional TTS or chat endpoint unavailable

Start a compatible local service at the configured endpoint, or use routes that do not require that optional service.
