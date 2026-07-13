# TasteCode Commercial Licensing Design And Implementation Plan

Status: Draft  
Owner: Product / Platform / Security  
Scope: TasteCode desktop/local runtime, Flutter clients, cloud licensing server, online payments, seat/device management, and anti-crack controls.

## 1. Goals

Build a commercial licensing system where:

- Each customer pays online and receives access to a subscription/license plan.
- Plans are seat based: examples: 1 seat, 3 seats, 5 seats, team/custom packages.
- Each seat can activate one or more configured devices, depending on product policy.
- Each device has its own generated key pair and registered device identity.
- The licensing server signs license entitlements using a private signing key.
- TasteCode binaries verify licenses locally using embedded public keys.
- TasteCode can work offline for a limited grace period after successful online activation.
- The system raises the cost of cracking/tampering while accepting that no client-side software protection is perfect.

## 2. Non-Goals And Reality Check

No software-only licensing system can fully prevent a skilled attacker from patching binaries, bypassing network checks, or faking local state. The goal is layered protection:

1. Make casual copying impossible.
2. Make simple keygen/crack attempts fail by using server-signed licenses.
3. Detect abnormal activation and usage patterns server side.
4. Make tampering expensive with obfuscation, integrity checks, and feature gating.
5. Keep legitimate users productive with clear activation, deactivation, and recovery flows.

## 3. Existing Architecture Fit

TasteCode already has useful foundations:

- Go CLI/runtime entry: `go/cmd/tastecode/main.go` delegates to `go/internal/tastecodeapp`.
- Local runtime API and web UI: `go/internal/webui`.
- Gateway/auth/storage domain: `go/internal/gateway`.
- Flutter desktop UI: `clients/flutter/tastecode_ui`.
- Flutter iOS/mobile pairing/auth paths: `clients/flutter/tastecode_ios`.
- Local state root: `.tastecode/`.
- Existing auth/pairing concepts can inform device registration and runtime access.

Recommended placement:

```text
go/internal/license/                 # Local client-side license verification package
  types.go                           # License claims, entitlements, activation response DTOs
  fingerprint.go                     # Stable privacy-preserving device fingerprint helpers
  keypair.go                         # Device key generation/loading
  verifier.go                        # Ed25519/JWS signature verification and policy checks
  store.go                           # Encrypted/local license cache under .tastecode/license
  client.go                          # HTTPS calls to licensing server
  enforcement.go                     # Feature gate helpers

go/internal/gateway/license_*        # Cloud/server-side license domain if using current gateway
  license_types.go
  license_repository.go
  license_server_handlers.go
  license_payments.go
  license_webhooks.go
  license_audit.go

clients/flutter/tastecode_ui/lib/src/license/
  license_models.dart
  license_api_client.dart
  license_activation_view.dart
  license_status_badge.dart
```

If the licensing server is deployed separately from the local runtime, keep the domain package and database schema similar but expose it through a hosted service such as `license.tastecode.com`.

## 4. Core Concepts

### 4.1 Account

Represents a paying customer or organization.

Fields:

- `account_id`
- `email`
- `billing_customer_id` from Stripe/Paddle/etc.
- `status`: active, trialing, past_due, canceled, banned
- `created_at`, `updated_at`

### 4.2 Plan / Package

Examples:

| Plan | Seats | Example price | Notes |
|---|---:|---:|---|
| Individual | 1 | $X/month | One user / one primary device policy |
| Small Team | 3 | $Y/month | 3 seats, team management |
| Team | 5 | $Z/month | 5 seats, volume discount |
| Business | Custom | Custom | Invoice, SSO, support |

Fields:

- `plan_id`
- `seat_count`
- `max_devices_per_seat`
- `feature_flags`
- `monthly_price_id`
- `annual_price_id`

### 4.3 Seat

A seat is an assignable entitlement within a subscription.

Fields:

- `seat_id`
- `account_id`
- `assigned_user_email`
- `status`: available, assigned, suspended
- `device_limit`

### 4.4 Device

Each installed TasteCode instance registers as a device.

Fields:

- `device_id`
- `seat_id`
- `account_id`
- `device_public_key`
- `device_fingerprint_hash`
- `device_name`
- `platform`: macos, windows, linux, ios
- `app_version`
- `last_seen_at`
- `status`: active, deactivated, blocked, suspicious

### 4.5 License Token

A signed entitlement document returned to the app after activation or refresh.

Use Ed25519 or ES256 signatures. Ed25519 is simpler and fast in Go/Dart.

Example license claims:

```json
{
  "iss": "tastecode-license-server",
  "aud": "tastecode-app",
  "sub": "account_123",
  "license_id": "lic_123",
  "seat_id": "seat_123",
  "device_id": "dev_123",
  "device_pubkey_thumbprint": "...",
  "plan": "team_5",
  "seat_count": 5,
  "features": ["local_runtime", "agents", "plugins", "mobile_pairing"],
  "status": "active",
  "issued_at": 1760000000,
  "expires_at": 1760604800,
  "offline_grace_until": 1761209600,
  "app_min_version": "1.0.0",
  "app_max_version": "2.x",
  "nonce": "random"
}
```

The server signs these claims. The app verifies the signature with the embedded public key and then checks device binding, expiry, feature flags, and local policy.

## 5. Activation Protocol

### 5.1 First Launch

1. App starts.
2. Local license package checks `.tastecode/license/license.json` or OS keychain/secure storage.
3. If no license exists, app enters limited mode and displays activation UI.
4. User chooses:
   - Sign in / buy license
   - Enter activation code
   - Start trial, if enabled

### 5.2 Device Key Pair

On first activation:

1. Generate a device Ed25519 key pair locally.
2. Store private key in OS secure storage where possible:
   - macOS Keychain
   - Windows Credential Manager / DPAPI
   - Linux Secret Service, or encrypted file fallback
   - iOS Keychain
3. Never send the private key to the server.
4. Send only public key and a privacy-preserving fingerprint hash.

### 5.3 Device Fingerprint

Build a stable but privacy-conscious fingerprint from a weighted set:

- OS name/version
- machine ID where available
- CPU architecture
- hostname hash
- app install ID
- keychain-generated install secret

Avoid collecting raw serial numbers unless legally reviewed. Hash with server-side salt when possible.

Fingerprint should support fuzzy matching. Hardware changes should not immediately lock out real users.

### 5.4 Online Activation Request

Client sends:

```json
{
  "activation_code_or_session_token": "...",
  "device_public_key": "...",
  "device_fingerprint_hash": "...",
  "device_name": "Alice MacBook Pro",
  "platform": "macos",
  "app_version": "1.0.0"
}
```

Server checks:

- Payment/subscription status is active or trialing.
- Requested plan has available seats.
- Seat has room for this device.
- Device/public key is not blocked.
- Activation rate limits and fraud checks pass.

Server returns:

```json
{
  "license_token": "base64url(header).base64url(payload).base64url(signature)",
  "refresh_after": "2026-07-14T00:00:00Z",
  "server_time": "2026-07-13T00:00:00Z"
}
```

## 6. License Refresh And Offline Mode

Recommended timing:

- License token validity: 24 hours to 7 days.
- Offline grace: 7 to 30 days depending on plan.
- Refresh attempts: on app start, then periodically while app is running.

Behavior:

- If online and subscription active: refresh license silently.
- If offline but license is within grace: keep working and show subtle status.
- If grace expired: block premium features and ask user to reconnect.
- If server says canceled/past_due: show clear billing action, allow short grace if desired.
- If device blocked: stop premium features immediately after refresh.

## 7. Payment And Seat Management

Recommended payment provider: Stripe or Paddle.

Stripe is flexible; Paddle handles merchant-of-record tax complexity. Choose based on business needs.

### 7.1 Checkout Flow

1. User clicks Buy/Upgrade in app or website.
2. App opens hosted checkout page.
3. Checkout has packages: 1, 3, 5 seats, custom contact sales.
4. Payment provider redirects to TasteCode account portal.
5. Licensing server receives webhook and creates/updates subscription and seats.
6. User signs in to app and activates device.

### 7.2 Webhooks

Handle idempotently:

- `checkout.session.completed`
- `customer.subscription.created`
- `customer.subscription.updated`
- `customer.subscription.deleted`
- `invoice.payment_succeeded`
- `invoice.payment_failed`
- `charge.refunded`

Webhook actions:

- Create account if needed.
- Update subscription status.
- Set seat count from purchased price/quantity.
- Add/remove available seats.
- Mark past_due/canceled accounts.
- Record audit events.

### 7.3 Seat Admin Portal

Needed features:

- See active plan and seat count.
- Invite users by email.
- Assign/unassign seats.
- See activated devices per seat.
- Deactivate lost/old devices.
- Upgrade/downgrade package.
- Open billing portal.

## 8. Local Enforcement Points

Add checks in multiple layers, not only the UI.

### 8.1 App Startup

In `go/internal/tastecodeapp` startup path:

- Initialize license manager.
- Validate cached license.
- Start background refresh.
- Expose license status to webui/Flutter.

### 8.2 Runtime Feature Gates

Protect valuable features in Go backend:

- conversation turns
- advanced agent/team execution
- plugins/MCP marketplace
- cloud gateway access
- mobile pairing
- long-running workers
- premium model routing features

Do not rely only on Flutter UI hiding buttons.

### 8.3 Web UI API

Add routes such as:

```text
GET  /api/license/status
POST /api/license/activate
POST /api/license/refresh
POST /api/license/deactivate
GET  /api/license/features
```

Frontend uses these for activation screens and status display.

## 9. Anti-Crack And Tamper-Resistance Strategy

### 9.1 Cryptographic Protection

- Use asymmetric signatures: server private key signs; app contains public key only.
- Rotate signing keys with `kid` in token header.
- Keep old public keys for token grace period.
- Device binds license to device public key thumbprint and fingerprint hash.
- Include expiry and server-issued nonce.
- Use TLS certificate pinning for license API if practical, but support safe key rotation.

### 9.2 Binary Hardening

For release builds:

- Strip symbols: Go `-ldflags="-s -w"`.
- Use platform notarization/signing.
- Add build-time public key embedding with version metadata.
- Consider commercial obfuscation for high-value releases.
- Avoid putting secrets, private keys, or payment credentials in the client.

### 9.3 Integrity Checks

Add lightweight checks:

- Validate executable signature where platform supports it.
- Check critical resource hashes.
- Detect debugger/instrumentation only as signal, not as sole blocker.
- Send tamper signals on next license refresh.

Avoid overly aggressive checks that break legitimate development or accessibility tools.

### 9.4 Server-Side Fraud Detection

Track:

- Too many activations per account.
- Frequent device changes.
- Many IP geographies in short time.
- Known leaked activation codes.
- Same fingerprint across many accounts.
- Failed license verification attempts.

Actions:

- Require re-authentication.
- Temporarily hold activation.
- Ask user to contact support.
- Block device/account only after clear evidence.

### 9.5 Feature Entitlement From Server

Do not ship all premium behavior as a simple boolean. Use server-signed feature flags:

- `feature.local_runtime`
- `feature.agents`
- `feature.plugins`
- `feature.mobile_pairing`
- `feature.team_admin`
- `limit.max_parallel_agents`
- `limit.max_projects`

This lets pricing evolve without a new app release.

## 10. Data Model Draft

```sql
accounts (
  id text primary key,
  email text not null,
  billing_customer_id text,
  status text not null,
  created_at timestamptz not null,
  updated_at timestamptz not null
);

subscriptions (
  id text primary key,
  account_id text not null references accounts(id),
  billing_subscription_id text unique,
  plan_id text not null,
  status text not null,
  seat_count integer not null,
  current_period_end timestamptz,
  created_at timestamptz not null,
  updated_at timestamptz not null
);

seats (
  id text primary key,
  account_id text not null references accounts(id),
  subscription_id text not null references subscriptions(id),
  assigned_email text,
  status text not null,
  device_limit integer not null,
  created_at timestamptz not null,
  updated_at timestamptz not null
);

devices (
  id text primary key,
  account_id text not null references accounts(id),
  seat_id text not null references seats(id),
  public_key text not null,
  public_key_thumbprint text not null unique,
  fingerprint_hash text not null,
  device_name text,
  platform text,
  app_version text,
  status text not null,
  activated_at timestamptz not null,
  last_seen_at timestamptz,
  deactivated_at timestamptz
);

license_issuances (
  id text primary key,
  account_id text not null,
  seat_id text not null,
  device_id text not null,
  key_id text not null,
  token_hash text not null,
  issued_at timestamptz not null,
  expires_at timestamptz not null,
  revoked_at timestamptz
);

audit_events (
  id text primary key,
  account_id text,
  actor_id text,
  event_type text not null,
  metadata jsonb,
  created_at timestamptz not null
);
```

SQLite can be used for local/dev. Hosted production should use PostgreSQL.

## 11. API Draft

### Public/App APIs

```text
POST /v1/licenses/activate
POST /v1/licenses/refresh
POST /v1/licenses/deactivate
GET  /v1/licenses/status
GET  /v1/plans
POST /v1/billing/checkout-session
POST /v1/billing/portal-session
```

### Admin APIs

```text
GET    /v1/admin/accounts/{account_id}/subscription
GET    /v1/admin/accounts/{account_id}/seats
POST   /v1/admin/seats/{seat_id}/assign
POST   /v1/admin/seats/{seat_id}/unassign
GET    /v1/admin/seats/{seat_id}/devices
POST   /v1/admin/devices/{device_id}/deactivate
POST   /v1/admin/devices/{device_id}/block
```

### Webhook APIs

```text
POST /v1/webhooks/stripe
```

Validate webhook signatures and process with idempotency keys.

## 12. User Experience

### First launch unlicensed

Show:

- TasteCode requires activation.
- Buttons: Buy License, Sign In, Enter Activation Code.
- Link: Manage Billing / Contact Support.

### Licensed

Settings page shows:

- Plan name.
- Seat assignment.
- Device name.
- Renewal date.
- Offline grace status.
- Buttons: Refresh License, Deactivate Device, Manage Billing.

### Problems

- Payment failed: “Your subscription needs attention. TasteCode will continue until DATE.”
- Seat limit: “All seats are in use. Deactivate another device or upgrade.”
- Offline expired: “Connect to the internet to refresh your license.”
- Blocked device: “This device has been deactivated. Contact support if this is wrong.”

## 13. Implementation Phases

### Phase 0 — Product And Policy Decisions

Decide:

- Exact packages and prices for 1/3/5 seats.
- Devices per seat: recommended 1 active desktop + optional 1 mobile companion.
- Trial policy.
- Offline grace length.
- Refund/cancellation behavior.
- Whether Paddle or Stripe owns billing.

Deliverables:

- Pricing matrix.
- Terms of service language for activation, device limits, and telemetry.
- Privacy policy update for device fingerprint and fraud signals.

### Phase 1 — Local License Core

Implement `go/internal/license`:

- License claim structs.
- Ed25519 signature verification.
- Device key pair generation and secure storage abstraction.
- Local license cache under `.tastecode/license`.
- Offline grace policy.
- Unit tests for valid/expired/wrong-device/tampered tokens.

Acceptance:

- A test-signed license enables features.
- A modified token fails verification.
- A license for another device fails.
- Expired license enters grace or blocked state as configured.

### Phase 2 — Local API And Flutter UI

Implement webui routes:

- `GET /api/license/status`
- `POST /api/license/activate`
- `POST /api/license/refresh`
- `POST /api/license/deactivate`

Implement Flutter activation/status UI:

- Activation screen.
- Settings license panel.
- Status badge.
- Error states.

Acceptance:

- Unlicensed app shows activation.
- Activation stores license and updates UI.
- Feature gates are enforced in Go backend.

### Phase 3 — Hosted License Server MVP

Implement hosted service using current gateway patterns or separate service:

- Accounts.
- Plans.
- Subscriptions.
- Seats.
- Devices.
- License signing.
- Activation/refresh/deactivation APIs.
- PostgreSQL migrations.
- Audit logging.

Acceptance:

- Can create an account/subscription manually.
- Can activate device if seat is available.
- Cannot activate when seats are full.
- Refresh returns updated entitlements.
- Revoked/blocked device loses access after refresh.

### Phase 4 — Payment Integration

Add Stripe/Paddle:

- Checkout session creation.
- Billing portal.
- Webhook signature validation.
- Subscription status sync.
- Seat count sync from purchased package.
- Idempotent webhook processing.

Acceptance:

- Buying 1/3/5 seat packages creates matching seats.
- Upgrade from 1 to 3 seats adds seats.
- Downgrade handles extra assigned seats safely at next renewal.
- Payment failure changes account to grace/past_due.

### Phase 5 — Admin Portal And Support Tools

Build:

- Customer seat management.
- Device list/deactivation.
- Support dashboard.
- Audit event viewer.
- Manual comp/refund/admin override controls.

Acceptance:

- Customer can deactivate old device and activate a new one.
- Admin can inspect license history and unblock mistakes.

### Phase 6 — Hardening And Release Security

Add:

- Release signing/notarization checks.
- Build hardening flags.
- Public key rotation support.
- Optional TLS pinning.
- Fraud detection jobs.
- Security logging.
- Pen-test pass against simple token editing, replay, and seat bypass.

Acceptance:

- Tampered license rejected.
- Old signing key remains valid only during allowed rotation window.
- Basic binary patch attempts are at least detected in telemetry or break integrity checks.

## 14. Testing Plan

### Unit Tests

- Signature verification.
- Token parsing.
- Device fingerprint matching.
- Expiry/grace policy.
- Entitlement feature checks.
- Seat counting logic.
- Webhook idempotency.

### Integration Tests

- Activate device with available seat.
- Seat limit reached.
- Deactivate and reactivate.
- Payment webhook updates seat count.
- Subscription canceled/past_due behavior.
- Flutter model compatibility for license status API.

### Security Tests

- Modify license JSON payload without resigning.
- Replay license from another device.
- Expired token replay.
- Fake server time/local clock rollback.
- Activation brute force/rate limit.
- Webhook signature spoof.

## 15. Operational Requirements

- Keep license signing private key in KMS/secret manager, never in source code.
- Use separate dev/staging/prod signing keys.
- Record key IDs and support rotation.
- Back up licensing database.
- Build customer support procedures for lost devices and false positives.
- Monitor activation errors, payment webhook failures, and fraud signals.

## 16. Recommended Defaults

- Signature: Ed25519 signed JWS-like compact token.
- Payment: Stripe for MVP, Paddle if tax/merchant-of-record is priority.
- Trial: 7 or 14 days, account-bound, one trial per verified payment/email/device fingerprint cluster.
- Token lifetime: 3 days.
- Offline grace: 14 days for paid plans.
- Device policy: 1 desktop per seat, plus 1 mobile companion if mobile is not a full seat.
- Seat packages: 1, 3, 5 seats; annual discount.
- Enforcement: backend Go runtime gates plus UI state, not UI-only.

## 17. Open Questions

1. Should mobile companion devices consume a paid seat?
2. Is TasteCode sold per individual, per organization, or both?
3. Should there be a free/community tier with reduced features?
4. Which payment provider is preferred: Stripe or Paddle?
5. What features are premium vs always available?
6. How long should offline use be allowed?
7. What customer support SLA is needed for locked-out users?
8. Is hosted account login already selected, such as Clerk, custom email magic link, or OAuth?

## 18. Immediate Next Step

Start with Phase 0 and Phase 1:

1. Confirm pricing/packages and device policy.
2. Implement `go/internal/license` with local signed-license verification.
3. Add a dev-only license generator for tests, not shipped in production binaries.
4. Gate one high-value backend operation behind `license.RequireFeature(...)`.
5. Add webui and Flutter license status surfaces.

This creates a safe foundation before adding payment and cloud automation.
