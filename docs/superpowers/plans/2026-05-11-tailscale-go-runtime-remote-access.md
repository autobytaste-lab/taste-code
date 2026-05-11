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
      "scopes": ["all:read"]
    }
  }
}
```

Rules:

- `enabled` only controls runtime tailnet joining; `adminAPI.enabled` controls API-based device/user management.
- `authKey`, `clientSecret`, `oauthClientSecret`, and `apiKey` are secrets. The structured settings UI shows presence/source only.
- `hostname` defaults to a stable sanitized value such as `tastecode-<runtimeID>` or `tastecode-<short-host>-<workspace-hash>`.
- `stateDir` defaults under `.tastecode/tailscale/<hostname>` or user config for non-workspace monitor mode.
- `allowFunnel` is opt-in. When enabled, the runtime uses Tailscale Funnel and pairing auth must stay enabled for browser/API access.
- Read-only admin views default to Tailscale `all:read` because current Tailscale Trust Credentials docs define it as read-only tailnet access. Add write-capable scopes such as `devices:core` or `auth_keys` only when mutation routes are intentionally enabled.

---

## Implementation Tasks

### Task 1: Dependency and Compatibility Spike

- [x] Check the current Go toolchain and module constraints. The local repo declared `go 1.24.0`; current Tailscale source requires a newer Go version.
- [x] Try adding `tailscale.com/tsnet` and `tailscale.com/client/tailscale/v2` at current versions.
- [x] If latest modules require a Go bump, choose between:
  - pinning the newest compatible versions, or
  - explicitly upgrading the repo Go version and CI/toolchain.
- [x] Record the chosen versions and the reason in this plan.
- [x] Do not import unstable `tailscale.com/internal/...` packages.

Chosen versions: `tailscale.com v1.98.1`, `tailscale.com/client/tailscale/v2 v2.9.0`, and Go module version `go 1.26.2`. The latest Tailscale module required Go >= 1.26.2, so the implementation uses the current module versions rather than pinning older Tailscale packages.

### Task 2: Add Typed Config, Defaults, and Redaction

- [x] Add `TailscaleConfig` and `TailscaleAdminAPIConfig` to `go/internal/config/types.go` or a focused config file.
- [x] Add default JSON with Tailscale disabled.
- [x] Parse both settings JSON and env overrides:
  - `TASTECODE_TAILSCALE_ENABLED`
  - `TASTECODE_TAILSCALE_AUTHKEY`
  - `TASTECODE_TAILSCALE_CLIENT_ID`
  - `TASTECODE_TAILSCALE_CLIENT_SECRET`
  - `TASTECODE_TAILSCALE_TAILNET`
  - `TASTECODE_TAILSCALE_OAUTH_CLIENT_ID`
  - `TASTECODE_TAILSCALE_OAUTH_CLIENT_SECRET`
- [x] Validate hostname, tag names, state directory, port, and URL-like fields.
- [x] Extend workspace settings views to redact all Tailscale secrets and expose secret status.
- [x] Add tests for defaults, parsing, invalid tags, secret redaction, unknown-field preservation, and environment override precedence.

### Task 3: Build the Runtime Tailnet Node

- [x] Create `go/internal/tailnet.RuntimeNode`.
- [x] Wrap `tsnet.Server` with an interface so unit tests do not need a real tailnet.
- [x] Initialize `tsnet.Server` with hostname, dir/store, auth key or OAuth client credentials, tags, and ephemeral mode.
- [x] Implement `Start(ctx)` with clear startup status:
  - disabled
  - waiting for auth
  - connecting
  - online
  - failed
  - Current implementation maps `tsnet` local backend states into `waiting_for_auth`, `connecting`, and `online`, and exposes the auth URL when user authorization is required.
- [x] Implement the private-tailnet HTTP listener using `Server.Listen`; Task 4 now wires it into the runtime API server.
- [x] Prefer `ListenTLS` later if MagicDNS/cert behavior is validated for the runtime UX.
  - Decision recorded for v1: keep private tailnet serving on `Server.Listen` and use Tailscale Funnel for HTTPS/public access. `ListenTLS` remains a future enhancement after MagicDNS certificate UX is validated.
- [x] Expose `Status()` with hostname, IPs, tailnet FQDN when available, auth mode, and last error.
- [x] Ensure startup failure logs locally and does not break normal local runtime startup.

### Task 4: Serve Existing Runtime API Surfaces Over Tailscale

- [x] In app/runtime API mode, start the normal local listener exactly as today.
- [x] If Tailscale is enabled and `serveRuntimeAPI` is true, start a second HTTP server on the tsnet listener using the same handler/router as the local runtime API.
- [x] Keep app-level auth/permission checks active even though the listener is private to the tailnet.
- [x] In monitor mode, optionally serve the monitor coordinator UI over a tsnet listener when `serveMonitor` is true.
- [x] Add `/api/tailscale/status` so Flutter/current runtime clients can show remote URL/IP and failure state.
- [x] Add tests that local startup succeeds when the tailnet node fails.

### Task 5: Add Tailscale Admin API Client

- [x] Build `AdminClient` around `tailscale.com/client/tailscale/v2`.
- [x] Support auth modes:
  - OAuth client credentials first.
  - API key only as a fallback for private deployments.
  - Identity federation later if a deployment requires it.
- [x] Implement read methods:
  - [x] `ListDevices`, `GetDevice`
  - [x] `ListUsers`, `GetUser`
  - [x] `ListKeys`
  - [x] `GetPolicyRaw`, `GetTailnetSettings`
- [x] Implement guarded write methods:
  - authorize/deauthorize device
  - delete device
  - rename device
  - set tags
  - create/delete auth key
  - set policy with ETag
- [x] Normalize Tailscale API errors into typed UI-safe errors without leaking credentials.
  - Current write methods require validated inputs, return redacted `AdminError` values, emit audit events on success, and keep generated auth key material out of views/audit metadata. HTTP read endpoints now reuse the same safe error normalizer.
- [x] Add fake-server tests for auth headers, request paths, raw policy ETag, settings, and read-model conversion.
- [x] Add fake-server tests for admin API pagination/options where the upstream API supports them.
  - Error handling now has fake-server coverage for stale policy ETags and secret redaction. Device filter and user type/role option requests now have fake-server coverage.

### Task 6: Team and Policy Integration

- [x] Add policy inspection that checks whether required configured tags exist in `tagOwners`.
- [x] Extend policy inspection to verify whether OAuth/tag ownership explicitly permits the runtime to use the configured tags, with exact-tag-set-match-only cases called out separately.
- [x] Add a read-only policy preview:
  - [x] missing tags
  - [x] missing referenced groups, including admin/operator groups referenced by tag owners, ACLs, or grants
  - [x] missing grants/ACLs for configured runtime/monitor access destinations
  - [x] devices with unexpected tags
- [x] Expose the preview through `/api/tailscale/policy/preview` and the Flutter Settings Tailscale panel, including group/access signals.
- [x] Add a proposed policy patch generator, but do not auto-apply in v1 without explicit admin confirmation.
  - Current generator returns structured tag-owner updates, ACL additions, unresolved groups, notes, and a merge snippet through the read-only preview response.
- [x] Map TasteCode team-agent labels to Tailscale tags only when the policy allows the configured OAuth client to assign those tags.
- [x] Keep TasteCode team IDs separate from Tailscale groups. Use labels to correlate, not to redefine identity.
- [x] Add HuJSON parsing tests for policy preview.
- [x] Add tests for HuJSON policy preservation and ETag conflict handling.

### Task 7: Runtime API and Flutter UX

- [x] Extend the current runtime settings response/DTO with redacted Tailscale config and secret presence.
- [x] Add Settings controls:
  - enable Tailscale remote access
  - hostname
  - tags
  - ephemeral node toggle
  - serve runtime API toggle
  - serve monitor toggle
  - admin API enabled toggle
  - tailnet name
  - credential presence rows
- [x] Add a read-only Remote Access status panel:
  - disabled/connecting/online/failed
  - hostname
  - Tailscale IPs
  - remote runtime API URL when available
  - last error
- [x] Add read-only Devices and Users tables after admin API read support lands.
- [x] Add read-only Policy Preview panel for required tags, missing policy tags, and unexpected device tags.
- [x] Gate mutations behind explicit UI confirmations and runtime permission checks.
  - Runtime API mutation routes require an exact confirmation token and a writer-capable admin client. Tailnet-served runtime APIs force pairing-token auth, and CORS now permits guarded mutation verbs/headers. Flutter remains read-first unless explicit mutation controls are added later.
- [x] Add Flutter model tests for redacted settings, Tailnet status, and admin read models.
- [x] Add widget tests for disabled states and status rendering.

### Task 8: Security and Operational Guardrails

- [x] Never log auth keys, OAuth secrets, API keys, or generated auth keys.
  - Current admin error/audit path redacts Tailscale key material and omits generated auth keys. Runtime startup logs hostname/state-dir only, and cached admin reads do not emit credential-bearing request data.
- [x] Keep public Funnel opt-in through `tailscale.allowFunnel`.
- [x] Treat Tailscale as network access control, not as a replacement for TasteCode permissions.
- [x] Require explicit confirmation for device and policy mutations.
- [x] Add audit log events for all admin API mutations.
- [x] Refuse policy writes when the current ETag is stale.
- [x] Rate-limit admin API calls and cache read responses briefly to avoid hammering the API from UI refreshes.
- [x] Document required Tailscale policy tags and OAuth scopes.
  - See `docs/tailscale-remote-access.md`.

### Task 9: Testing Strategy

- [x] Unit-test config validation/redaction.
- [x] Unit-test runtime node behavior through fake `tsnet` interfaces.
- [x] HTTP-test runtime status/admin endpoints with fake admin clients.
- [x] Fake Tailscale API tests for device/user/key/policy/settings read operations.
- [x] HTTP-test guarded mutation endpoints and confirmation failures with fake admin writers.
- [x] Unit-test policy preview parsing and Flutter API/view models.
- [x] Gated live integration tests behind:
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
  - Local runtime/UI smoke passed during implementation. Full tailnet-device and admin-list smoke remains credential-gated and requires a valid `tskey-auth-...` auth key plus OAuth credentials.

### Task 10: Rollout Order

- [x] Phase 1: Config, redaction, dependency spike.
- [x] Phase 2: Runtime `tsnet` node and remote runtime API status, no admin API.
- [x] Phase 3: Read-only admin API for devices and users.
- [x] Phase 4: Device mutations with confirmation and audit logs.
- [x] Phase 5: Team/tag/policy preview and optional guarded policy writes.
- [x] Phase 6: Monitor coordinator remote access and fleet-level views.

---

## Acceptance Criteria

- A configured Go runtime can join a tailnet using `tsnet` and expose the current runtime API through a Tailscale-only listener.
- Local runtime startup still works when Tailscale is disabled or unavailable.
- The Settings tab shows Tailscale config with all secrets redacted.
- Admin API read mode can list devices and users using OAuth credentials.
- Device mutations are unavailable unless admin API write mode is configured and the user explicitly confirms the operation.
- TasteCode team-agent concepts are correlated with Tailscale tags/groups without replacing existing team-agent state.
- Tests cover config, redaction, fake tailnet startup, runtime API status, and fake Tailscale API device/user operations.
