# Tailscale Go Runtime Remote Access Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Integrate Tailscale into the TasteCode Go runtime so operators can securely reach runtimes over a tailnet, inspect and manage tailnet devices, view users, and map TasteCode teams to Tailscale users/groups/tags without exposing local runtime ports to the public internet.

**Architecture:** Add a focused Go `internal/tailnet` package. Runtime remote access uses `tailscale.com/tsnet` so the Go process can join a tailnet and serve selected TasteCode runtime endpoints on a Tailscale-only listener. Device/user/team administration uses the official `tailscale.com/client/tailscale/v2` HTTP API client, with OAuth credentials preferred over broad API keys. Existing monitor, settings, team-agent, and Flutter runtime surfaces consume this package through typed runtime APIs.

**Tech Stack:** Go, `tailscale.com/tsnet`, `tailscale.com/client/tailscale/v2`, existing `go/internal/config`, `go/internal/monitor`, `go/internal/runtime`, `cmd/tastecode` wiring, Flutter Settings tab, and the current Go runtime API/app-bridge patterns.

**Primary references:**
- Tailscale repository: https://github.com/tailscale/tailscale
- `tsnet` docs: https://tailscale.com/docs/features/tsnet
- `tsnet` Go package: https://pkg.go.dev/tailscale.com/tsnet
- Tailscale API reference: https://tailscale.com/docs/reference/tailscale-api
- Tailscale OAuth clients: https://tailscale.com/docs/features/oauth-clients
- Official Go API client: https://github.com/tailscale/tailscale-client-go-v2

---

## Product Scope

### Remote Runtime Access

Expose selected runtime surfaces over a private tailnet:

- TasteCode runtime HTTP/API surface used by the active app shell.
- Central monitor coordinator UI when running `tastecode monitor`.
- Optional runtime diagnostics/status endpoint.
- Optional runtime-to-runtime HTTP client for future distributed worker coordination.

Remote access must be opt-in. Local loopback serving remains the default.

### Device Management

Provide read-first tailnet device management:

- List devices with owner, hostname, Tailscale IPs, OS, version, tags, authorization state, key expiry, last seen, online-ish status if available, and node ID.
- Open a device detail view.
- Mutations behind explicit admin confirmation: authorize/deauthorize, rename, delete, set tags, set key settings, and manage enabled subnet routes when needed.

Use Tailscale `NodeID` where available because the official client recommends it over numeric device IDs.

### User Management

Provide user visibility before mutation:

- List tailnet users filtered by role/type when supported by the API client.
- Show display name, login name, role, type, created time, and tailnet ID.
- Do not attempt identity-provider user lifecycle management in v1. Tailscale user invitations, SCIM/IdP group sync, and billing/admin ownership remain external admin-console concerns unless a later API-backed scope is approved.

### Team Mapping

TasteCode already has app-level team/agent concepts. Tailscale integration should not invent a separate app team database. Map network access like this:

- TasteCode runtime fleet: `tag:tastecode-runtime`.
- TasteCode autonomous/worker lanes: `tag:tastecode-agent`.
- Monitor/coordinator: `tag:tastecode-monitor`.
- Admin operators: `group:tastecode-admins` or IdP-synced groups referenced in the tailnet policy.
- Project/team labels: stored as TasteCode runtime labels and optionally mirrored to Tailscale device tags when the tag owner policy allows it.

Team access is enforced through Tailscale policy grants/ACLs and tags. TasteCode remains responsible for chat, tool permissions, workspace permissions, and team-agent orchestration.

---

## File Structure

Create:

- `go/internal/tailnet/config.go`
  - Runtime/admin config DTOs, defaults, validation, secret field detection, and redaction helpers.

- `go/internal/tailnet/runtime_node.go`
  - `tsnet.Server` wrapper with `Start`, `Close`, `ListenHTTP`, `Status`, `TailscaleIPs`, and `HTTPClient`.

- `go/internal/tailnet/admin_client.go`
  - Thin wrapper around `tailscale.com/client/tailscale/v2` for devices, users, auth keys, tailnet settings, and policy file operations.

- `go/internal/tailnet/policy.go`
  - Helpers for reading policy, validating required tags/groups/grants, producing proposed policy patches, and applying policy writes with ETag/If-Match protection.

- `go/internal/tailnet/server.go`
  - Runtime API handlers for `/api/tailscale/status`, `/api/tailscale/devices`, `/api/tailscale/users`, `/api/tailscale/policy/preview`, and guarded mutation endpoints.

- `go/internal/tailnet/*_test.go`
  - Unit tests with fake `tsnet` and fake Tailscale API HTTP servers.

Modify:

- `go/go.mod`, `go/go.sum`
  - Add Tailscale modules after a dependency compatibility spike.

- `go/internal/config/types.go`
  - Add `TailscaleConfig` under `RuntimeFeatureConfig` and defaults in `DefaultSettingsJSON`.

- `go/internal/config/workspace_settings.go`
  - Include redacted Tailscale settings and secret presence in workspace settings views.

- `go/cmd/tastecode/main.go`
  - Start remote tailnet listeners when configured for runtime API and monitor modes.

- Current Go runtime API server package/file
  - Register Tailscale status/admin endpoints, guarded by existing local API protection plus an explicit remote-admin policy.

- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Add Tailscale settings/status/device/user models.

- `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart` or the current settings component
  - Add a Tailscale section to the Settings tab and read-only device/user views.

---

## Configuration Shape

Add a new workspace settings section:

```json
{
  "tailscale": {
    "enabled": false,
    "hostname": "",
    "stateDir": "",
    "authKey": "",
    "clientID": "",
    "clientSecret": "",
    "ephemeral": true,
    "tags": ["tag:tastecode-runtime"],
    "serveRuntimeAPI": true,
    "serveMonitor": false,
    "listenPort": 8765,
    "allowFunnel": false,
    "adminAPI": {
      "enabled": false,
      "tailnet": "",
      "oauthClientID": "",
      "oauthClientSecret": "",
      "apiKey": "",
      "scopes": ["devices:core"]
    }
  }
}
```

Rules:

- `enabled` only controls runtime tailnet joining; `adminAPI.enabled` controls API-based device/user management.
- `authKey`, `clientSecret`, `oauthClientSecret`, and `apiKey` are secrets. The structured settings UI shows presence/source only.
- `hostname` defaults to a stable sanitized value such as `tastecode-<runtimeID>` or `tastecode-<short-host>-<workspace-hash>`.
- `stateDir` defaults under `.tastecode/tailscale/<hostname>` or user config for non-workspace monitor mode.
- `allowFunnel` remains false in v1. Public Funnel exposure requires a separate plan and stronger app auth review.
- Verify exact OAuth scope names against the interactive API docs during implementation. Start with read-only scopes for device/user views and add write scopes only when mutation endpoints are enabled.

---

## Implementation Tasks

### Task 1: Dependency and Compatibility Spike

- [ ] Check the current Go toolchain and module constraints. The local repo currently declares `go 1.24.0`; current Tailscale source may require a newer Go version when building the full repo.
- [ ] Try adding `tailscale.com/tsnet` and `tailscale.com/client/tailscale/v2` at current versions in a throwaway branch.
- [ ] If latest modules require a Go bump, choose between:
  - pinning the newest compatible versions, or
  - explicitly upgrading the repo Go version and CI/toolchain.
- [ ] Record the chosen versions and the reason in this plan before coding.
- [ ] Do not import unstable `tailscale.com/internal/...` packages.

### Task 2: Add Typed Config, Defaults, and Redaction

- [ ] Add `TailscaleConfig` and `TailscaleAdminAPIConfig` to `go/internal/config/types.go` or a focused config file.
- [ ] Add default JSON with Tailscale disabled.
- [ ] Parse both settings JSON and env overrides:
  - `TASTECODE_TAILSCALE_ENABLED`
  - `TASTECODE_TAILSCALE_AUTHKEY`
  - `TASTECODE_TAILSCALE_CLIENT_ID`
  - `TASTECODE_TAILSCALE_CLIENT_SECRET`
  - `TASTECODE_TAILSCALE_TAILNET`
  - `TASTECODE_TAILSCALE_OAUTH_CLIENT_ID`
  - `TASTECODE_TAILSCALE_OAUTH_CLIENT_SECRET`
- [ ] Validate hostname, tag names, state directory, port, and URL-like fields.
- [ ] Extend workspace settings views to redact all Tailscale secrets and expose secret status.
- [ ] Add tests for defaults, parsing, invalid tags, secret redaction, unknown-field preservation, and environment override precedence.

### Task 3: Build the Runtime Tailnet Node

- [ ] Create `go/internal/tailnet.RuntimeNode`.
- [ ] Wrap `tsnet.Server` with an interface so unit tests do not need a real tailnet.
- [ ] Initialize `tsnet.Server` with hostname, dir/store, auth key or OAuth client credentials, tags, and ephemeral mode.
- [ ] Implement `Start(ctx)` with clear startup status:
  - disabled
  - waiting for auth
  - connecting
  - online
  - failed
- [ ] Implement `ListenHTTP(ctx, handler, port)` using `Server.Listen` for private-tailnet HTTP.
- [ ] Prefer `ListenTLS` later if MagicDNS/cert behavior is validated for the runtime UX.
- [ ] Expose `Status()` with hostname, IPs, tailnet FQDN when available, auth mode, and last error.
- [ ] Ensure startup failure logs locally and does not break normal local runtime startup.

### Task 4: Serve Existing Runtime API Surfaces Over Tailscale

- [ ] In app/runtime API mode, start the normal local listener exactly as today.
- [ ] If Tailscale is enabled and `serveRuntimeAPI` is true, start a second HTTP server on the tsnet listener using the same handler/router as the local runtime API.
- [ ] Keep app-level auth/permission checks active even though the listener is private to the tailnet.
- [ ] In monitor mode, optionally serve the monitor coordinator UI over a tsnet listener when `serveMonitor` is true.
- [ ] Add `/api/tailscale/status` so Flutter/current runtime clients can show remote URL/IP and failure state.
- [ ] Add tests that local startup succeeds when the tailnet node fails.

### Task 5: Add Tailscale Admin API Client

- [ ] Build `AdminClient` around `tailscale.com/client/tailscale/v2`.
- [ ] Support auth modes:
  - OAuth client credentials first.
  - API key only as a fallback for private deployments.
  - Identity federation later if a deployment requires it.
- [ ] Implement read methods:
  - `ListDevices`, `GetDevice`
  - `ListUsers`, `GetUser`
  - `ListKeys`
  - `GetPolicyRaw`, `GetTailnetSettings`
- [ ] Implement guarded write methods:
  - authorize/deauthorize device
  - delete device
  - rename device
  - set tags
  - create/delete auth key
  - set policy with ETag
- [ ] Normalize Tailscale API errors into typed UI-safe errors without leaking credentials.
- [ ] Add fake-server tests for auth headers, request paths, pagination/options where applicable, and error handling.

### Task 6: Team and Policy Integration

- [ ] Add policy inspection that checks whether required tags exist and whether OAuth/tag ownership permits the runtime to use them.
- [ ] Add a read-only policy preview:
  - missing tags
  - missing admin/operator groups
  - missing grants/ACLs for monitor/admin access
  - devices with unexpected tags
- [ ] Add a proposed policy patch generator, but do not auto-apply in v1 without explicit admin confirmation.
- [ ] Map TasteCode team-agent labels to Tailscale tags only when the policy allows the configured OAuth client to assign those tags.
- [ ] Keep TasteCode team IDs separate from Tailscale groups. Use labels to correlate, not to redefine identity.
- [ ] Add tests for HuJSON policy preservation and ETag conflict handling.

### Task 7: Runtime API and Flutter UX

- [ ] Extend the current runtime settings response/DTO with redacted Tailscale config and secret presence.
- [ ] Add Settings controls:
  - enable Tailscale remote access
  - hostname
  - tags
  - ephemeral node toggle
  - serve runtime API toggle
  - serve monitor toggle
  - admin API enabled toggle
  - tailnet name
  - credential presence rows
- [ ] Add a read-only Remote Access status panel:
  - disabled/connecting/online/failed
  - hostname
  - Tailscale IPs
  - remote runtime API URL when available
  - last error
- [ ] Add read-only Devices and Users tables after admin API read support lands.
- [ ] Gate mutations behind explicit UI confirmations and runtime permission checks.
- [ ] Add Flutter model tests and widget tests for redaction, disabled states, and status rendering.

### Task 8: Security and Operational Guardrails

- [ ] Never log auth keys, OAuth secrets, API keys, or generated auth keys.
- [ ] Keep public Funnel disabled.
- [ ] Treat Tailscale as network access control, not as a replacement for TasteCode permissions.
- [ ] Require explicit confirmation for device and policy mutations.
- [ ] Add audit log events for all admin API mutations.
- [ ] Refuse policy writes when the current ETag is stale.
- [ ] Rate-limit admin API calls and cache read responses briefly to avoid hammering the API from UI refreshes.
- [ ] Document required Tailscale policy tags and OAuth scopes.

### Task 9: Testing Strategy

- [ ] Unit-test config validation/redaction.
- [ ] Unit-test runtime node behavior through fake `tsnet` interfaces.
- [ ] HTTP-test runtime status/admin endpoints with fake admin clients.
- [ ] Fake Tailscale API tests for device/user/key/policy operations.
- [ ] Gated live integration tests behind:
  - `TASTECODE_TAILSCALE_LIVE=1`
  - `TASTECODE_TAILSCALE_TAILNET`
  - `TASTECODE_TAILSCALE_AUTHKEY`
  - `TASTECODE_TAILSCALE_OAUTH_CLIENT_ID`
  - `TASTECODE_TAILSCALE_OAUTH_CLIENT_SECRET`
- [ ] Manual smoke test:
  - start the current TasteCode app/runtime API mode
  - verify local URL still works
  - verify Tailscale URL works from another tailnet device
  - verify device/user list loads
  - verify disabled config produces no tailnet connection

### Task 10: Rollout Order

- [ ] Phase 1: Config, redaction, dependency spike.
- [ ] Phase 2: Runtime `tsnet` node and remote runtime API status, no admin API.
- [ ] Phase 3: Read-only admin API for devices and users.
- [ ] Phase 4: Device mutations with confirmation and audit logs.
- [ ] Phase 5: Team/tag/policy preview and optional guarded policy writes.
- [ ] Phase 6: Monitor coordinator remote access and fleet-level views.

---

## Acceptance Criteria

- A configured Go runtime can join a tailnet using `tsnet` and expose the current runtime API through a Tailscale-only listener.
- Local runtime startup still works when Tailscale is disabled or unavailable.
- The Settings tab shows Tailscale config with all secrets redacted.
- Admin API read mode can list devices and users using OAuth credentials.
- Device mutations are unavailable unless admin API write mode is configured and the user explicitly confirms the operation.
- TasteCode team-agent concepts are correlated with Tailscale tags/groups without replacing existing team-agent state.
- Tests cover config, redaction, fake tailnet startup, runtime API status, and fake Tailscale API device/user operations.
