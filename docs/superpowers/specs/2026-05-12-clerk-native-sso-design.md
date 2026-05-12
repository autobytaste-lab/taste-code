# Clerk Native SSO Design for TasteCode

Date: 2026-05-12

## Summary

TasteCode will add a Clerk-backed native SSO authentication shell for the Flutter macOS and iOS clients. Users must sign in before using the app. Clerk will provide native/social login for Google, Apple, Microsoft, and GitHub. The local Go runtime will enforce authentication by verifying Clerk JWTs during an exchange flow, mapping the verified identity into TasteCode runtime auth records, and requiring a TasteCode runtime session for protected API endpoints.

This first release is intentionally limited to authentication shell behavior: login, logout, current user display, local runtime enforcement, and local identity/session mapping. It does not include shared team projects, shared team runtimes, billing, hosted project storage, or TasteCode-specific organization permissions.

## Goals

- Require sign-in before the Flutter macOS and iOS apps expose normal TasteCode functionality.
- Use Clerk as the managed auth platform for Google, Apple, Microsoft, and GitHub login.
- Make the Go runtime, not just Flutter UI state, enforce authenticated access to protected local runtime APIs.
- Reuse the existing TasteCode gateway auth model: `runtime_users`, `runtime_identities`, and `runtime_auth_sessions` with `tcsess_` tokens.
- Keep v1 focused on authentication shell behavior while leaving clear extension points for future hosted/team features.

## Non-Goals

- Building a custom hosted TasteCode auth service.
- Directly verifying Google, Apple, Microsoft, or GitHub tokens in the Go runtime.
- Implementing shared team projects, shared team runtimes, billing, SCIM, enterprise SSO, or hosted dashboard behavior.
- Implementing fine-grained TasteCode permissions beyond “valid authenticated user can access the local runtime.”
- Implementing Clerk organization role enforcement in v1.

## Product Scope

V1 targets Flutter macOS and Flutter iOS. On app launch, the client must establish a signed-in Clerk session and exchange a current Clerk JWT with the local Go runtime before showing the normal TasteCode UI. If either Clerk sign-in or runtime exchange fails, the app remains in an auth shell state.

Signup is open for personal accounts. Clerk Organizations remain available for invited teams, but v1 does not expose shared team features. If organization claims are present in Clerk JWTs, TasteCode may store them as identity metadata but does not use them for authorization.

## Architecture

### High-Level Flow

1. Flutter starts and checks Clerk session state.
2. If no active Clerk session exists, Flutter shows the sign-in screen.
3. The user signs in through Clerk using Google, Apple, Microsoft, or GitHub.
4. Flutter requests a fresh Clerk session JWT.
5. Flutter sends the Clerk JWT to the Go runtime at `POST /api/auth/clerk/exchange`.
6. The Go runtime verifies the JWT using Clerk JWKS and configured issuer/audience/client constraints.
7. The runtime normalizes Clerk claims into a TasteCode external identity.
8. `gateway.AuthService` upserts a local `runtime_user` and `runtime_identity` with provider `clerk`.
9. The runtime creates a local `tcsess_` runtime auth session.
10. Flutter stores and uses the TasteCode runtime token for protected local API calls.
11. Protected runtime endpoints reject requests without a valid runtime session when auth is required.

### Provider Semantics

Clerk is the trusted identity broker. TasteCode records the local runtime identity as:

- `provider = "clerk"`
- `provider_subject = <Clerk user ID>`
- `email = <primary verified email when available>`
- `email_verified = <claim-derived verification state>`
- `display_name = <Clerk name/full name/username/email fallback>`
- `avatar_url = <Clerk profile image URL>`
- `groups = <optional Clerk organization/team claim strings>`

The underlying social provider, such as Google or GitHub, may be stored as non-authoritative metadata if Clerk exposes it conveniently. It must not become the primary runtime identity key in v1.

## Go Runtime Design

### Configuration

Add typed auth configuration that follows existing `config.RuntimeConfig` / `WebUIConfig` conventions. The exact location can be chosen during implementation, but the shape should support:

```json
{
  "auth": {
    "required": true,
    "providers": {
      "clerk": {
        "enabled": true,
        "issuer": "https://<clerk-instance>",
        "jwksURL": "https://<clerk-instance>/.well-known/jwks.json",
        "audience": "tastecode",
        "clientIDs": ["<macos-client-id>", "<ios-client-id>"],
        "keyCacheTTLSeconds": 3600,
        "allowedClockSkewSeconds": 60
      }
    }
  }
}
```

Runtime rules:

- Clerk is disabled unless configured.
- `auth.required=true` makes protected runtime API endpoints require a valid runtime auth session.
- Development bypasses must be explicit and limited to dev/test configuration, such as `TASTECODE_DEV_AUTH=1`.
- Runtime provider discovery must not expose Clerk secrets. Flutter receives public provider metadata only.

### Clerk Verifier

Add a focused Clerk verifier package or gateway component. It should have one clear responsibility: verify a Clerk JWT and return normalized claims. It should not create sessions, mutate repositories, or know about Flutter UI state.

Responsibilities:

- Fetch Clerk JWKS.
- Cache signing keys with a configurable TTL.
- Refresh JWKS on unknown `kid`.
- Verify token signature.
- Reject unsigned tokens and unsupported algorithms.
- Validate issuer, audience, expiry, not-before, issued-at, authorized party/client ID where configured, and allowed clock skew.
- Return normalized claims for the auth exchange handler.

### Auth Exchange Endpoint

Add:

`POST /api/auth/clerk/exchange`

Request body:

```json
{
  "token": "<clerk-session-jwt>"
}
```

Response: existing `RuntimeSessionResult` JSON shape, including:

- `token` (`tcsess_...`)
- `session`
- `user`
- `identity`

Behavior:

- Reject missing tokens with unauthorized.
- Reject invalid or expired Clerk tokens with unauthorized.
- Reject when Clerk is disabled or misconfigured with a structured configuration error.
- On valid tokens, upsert the local runtime identity and create a runtime auth session.
- Repeated exchanges for the same Clerk subject update the existing identity rather than creating duplicate users.

### Runtime Enforcement

When auth is required, protected endpoints must reject requests unless they include a valid `tcsess_` runtime token. The session validation path should reuse `AuthService.ValidateRuntimeAuthSession`.

Unauthenticated endpoints should be minimal:

- health/status endpoint with no sensitive workspace details,
- `GET /api/auth/providers`,
- `POST /api/auth/clerk/exchange`,
- `GET /api/auth/me` returning unauthenticated state when no valid session exists,
- `POST /api/auth/logout` so stale local state can be cleared safely.

Protected endpoints include workspace files, sessions, chat turns, tools, settings, MCP/plugin operations, Tailscale admin surfaces, gateway project APIs, and any runtime route that exposes or mutates local workspace state.

## Flutter macOS/iOS Design

### Startup State Machine

Flutter should gate app startup with explicit states:

1. `checkingAuth` — checking Clerk and local runtime token state.
2. `signedOut` — no valid Clerk session; show sign-in screen.
3. `exchangingToken` — Clerk session exists; exchanging JWT with runtime.
4. `authenticated` — runtime token is valid; show normal TasteCode UI.
5. `authError` — exchange or config failure; show a recoverable error.

The normal chat/runtime UI should not initialize protected runtime data until the app reaches `authenticated`.

### Clerk Integration

Flutter owns the Clerk session and sign-in UI for:

- Google,
- Apple,
- Microsoft,
- GitHub,
- logout,
- token refresh.

If Clerk Flutter SDK support is incomplete on macOS, the implementation may use a browser-based OAuth handoff on macOS while keeping iOS on the native/mobile-supported path. Both clients still produce a Clerk JWT and use the same runtime exchange endpoint.

### Runtime Token Handling

Flutter stores the TasteCode runtime token separately from Clerk SDK session state. The token must be treated as sensitive:

- Store it in platform secure storage where available.
- Clear it on logout.
- Never log it.
- Retry exchange when `/api/auth/me` reports unauthenticated or expired.
- Avoid initializing protected runtime views with a stale token.

### UI Scope

V1 UI adds only a minimal auth shell:

- loading/checking auth state,
- signed-out sign-in screen,
- auth exchange failure screen,
- signed-in account display,
- logout action.

No team project sharing or organization management UI is required in this release.

## API Provider Discovery

`GET /api/auth/providers` should include Clerk when enabled:

```json
{
  "id": "clerk",
  "label": "Clerk",
  "type": "managed_auth",
  "enabled": true,
  "required": true,
  "nativeProviders": ["google", "apple", "microsoft", "github"]
}
```

The existing Tailscale and development auth providers can remain for their existing use cases, but Flutter product mode should treat Clerk as required when configured with `auth.required=true`.

## Security Requirements

- Clerk JWTs are accepted only for exchange, not as long-lived app sessions.
- Protected runtime endpoints use TasteCode runtime session validation.
- The verifier must reject unsigned tokens, unsupported algorithms, expired tokens, wrong issuer, wrong audience, wrong client/authorized party, and invalid signatures.
- JWKS should be cached but refreshed on unknown key ID.
- Runtime sessions must expire and be revocable on logout.
- Tokens must not appear in logs, diagnostics, telemetry, error messages, or Flutter debug output.
- Auth errors should be structured and avoid leaking sensitive token details.

## Error Handling

The runtime should return structured errors for:

- Clerk not configured,
- Clerk disabled,
- missing token,
- invalid token,
- expired token,
- issuer mismatch,
- audience mismatch,
- authorized party/client mismatch,
- JWKS fetch failure,
- identity upsert failure,
- runtime session creation failure,
- expired or revoked runtime session.

Flutter should map these to clear user actions:

- sign in again,
- retry token exchange,
- show runtime auth configuration error,
- show offline/JWKS unavailable warning,
- clear stale token and return to sign-in.

## Testing Plan

### Go Tests

Add unit tests with fake JWKS and fake tokens:

- valid Clerk token is accepted,
- expired token is rejected,
- wrong issuer is rejected,
- wrong audience is rejected,
- unsupported algorithm is rejected,
- unknown `kid` triggers JWKS refresh,
- missing token returns unauthorized,
- valid exchange creates a `runtime_user`, `runtime_identity`, and runtime auth session,
- repeated exchange updates/reuses the same identity,
- invalid exchange does not create user/session records,
- protected endpoint rejects unauthenticated requests when auth is required,
- bootstrap auth endpoints remain reachable without a session,
- authenticated `tcsess_` requests pass.

### Flutter Tests

Add tests for:

- provider discovery model includes Clerk,
- signed-out app shows the auth shell instead of chat/runtime UI,
- successful token exchange transitions to main app,
- expired runtime token triggers re-exchange,
- logout clears runtime token and returns to sign-in,
- auth errors map to user-facing states.

## Rollout Plan

- Keep Clerk disabled by default until configured.
- Enable `auth.required=true` for the new Flutter product mode.
- Keep development escape hatches explicit and test-only/dev-only.
- Ship v1 as “Clerk-authenticated TasteCode app shell.”
- Defer team/org switching, hosted shared projects, billing, and remote team runtimes to later specs.

## Future Extension Points

- Hosted TasteCode auth broker that exchanges Clerk identity for TasteCode cloud tokens.
- Clerk Organization switching in Flutter.
- Team-scoped shared projects and runtime lists.
- TasteCode-specific authorization beyond simple authenticated access.
- Enterprise SSO/SCIM through Clerk or another B2B auth provider if future product requirements demand it.
