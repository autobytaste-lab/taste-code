# Flutter Client Signature Enforcement

## Goal
Restrict runtime API access to the Flutter TasteCode UI only. Other apps (curl, custom scripts, browser) are blocked even if they have valid auth tokens.

## Mechanism: Per-Request HMAC-SHA256 Signature
Flutter computes an HMAC-SHA256 signature on each request:
```
signature = HMAC-SHA256(clientSecret, clientID + ":" + path + ":" + timestamp + ":" + nonce)
```
Sent via `X-TasteCode-Client-Signature` header alongside `X-TasteCode-Client-ID` and `X-TasteCode-Client-Timestamp`.

**Why HMAC with timestamp + nonce:**
- Static tokens can be sniffed from tunnel logs → replay attacks
- Timestamp (60s window) prevents old request replay
- Random nonce prevents identical request replay
- Server knows the shared secret (configured at build) → cannot be forged without source

## Environment Variables

### Server-side
| Variable | Description | Default |
|----------|-------------|---------|
| `TASTECODE_FLUTTER_CLIENT_ID` | Accepted client ID (from Flutter build) | empty |
| `TASTECODE_FLUTTER_CLIENT_SECRET` | Shared secret for HMAC verification | empty |
| `TASTECODE_REQUIRE_FLUTTER_CLIENT` | When `1`, only Flutter-signed requests allowed | empty (disabled) |
| `TASTECODE_FLUTTER_TIMESTAMP_TOLERANCE_SECONDS` | Max age of signed requests | 60 |

### Flutter build (compile-time constants)
| Variable | Description |
|----------|-------------|
| `TASTECODE_CLIENT_ID` | Flutter app client identifier |
| `TASTECODE_CLIENT_SECRET` | Flutter app shared secret for HMAC signing |

## Implementation

### Go Side (webui package)

1. **New file: `client_signature.go`**
   - `ClientSignatureConfig` struct
   - `ClientSignatureConfigFromEnv()` reads env vars
   - `withClientSignature(*authSecurity) func(http.Handler) http.Handler` middleware:
     - When enforced: must have valid client signature (or existing auth)
     - When not enforced: optional client signature (backwards compatible)
   - `validateClientSignature(r, cfg *ClientSignatureConfig) bool`:
     - Extract `X-TasteCode-Client-ID`, `X-TasteCode-Client-Signature`, `X-TasteCode-Client-Timestamp`, `X-TasteCode-Client-Nonce`
     - Verify client ID matches configured
     - Verify timestamp within tolerance
     - Compute expected HMAC and compare with signature
     - Reject expired, unknown, or invalid signatures

2. **Middleware chain update** (`server.go`):
   ```
   handler := server.withLicenseGate(server.routes())
   handler = server.withClientSignature(server.authSecurity)(handler)  // NEW: outermost
   handler = server.withPairingAuth(handler)
   handler = withRuntimeAPICORS(handler)
   ```

3. **Pairing auth update** (`auth_pairing_handlers.go`):
   - `withPairingAuth` also accepts valid client signature as an auth method
   - This handles the non-enforced case where client signature is optional

### Flutter Side

1. **New file**: `lib/src/data/client_signature.dart`
   - `ClientSignature` class with client ID, secret
   - `computeSignature(path, timestamp, nonce)` → HMAC-SHA256 base64
   - Build-time constants from `--dart-define`

2. **Update** `_TasteCodeAuthClient` (`runtime_models.dart` / `runtime_models_api.dart`):
   - Inject `X-TasteCode-Client-ID` header
   - Inject `X-TasteCode-Client-Timestamp` header (Unix epoch seconds)
   - Inject `X-TasteCode-Client-Nonce` header (random hex)
   - Inject `X-TasteCode-Client-Signature` header (HMAC-SHA256)

3. **Update** `LicenseApiClient` (`license_api_client.dart`):
   - Same headers (license endpoints are Flutter-only too)

## Build Integration

### Go runtime restart script (`restart_runtime_and_web.sh` / `restart_tastecode_codes.sh`)
- Add `TASTECODE_FLUTTER_CLIENT_ID` and `TASTECODE_FLUTTER_CLIENT_SECRET` env vars
- Optionally add `TASTECODE_REQUIRE_FLUTTER_CLIENT=1` when ready for enforcement

### Flutter build
- Add `--dart-define=TASTECODE_CLIENT_ID=... --dart-define=TASTECODE_CLIENT_SECRET=...` to build commands
- Secrets stored securely, committed to env file, not in source

## Security Notes

- **Does not replace auth**: Client signature is IN ADDITION to pairing/auth tokens
- **Replay protection**: Timestamp window + random nonce prevents replay from tunnel logs
- **Secret rotation**: Change `TASTECODE_FLUTTER_CLIENT_SECRET` and rebuild Flutter client
- **Dev mode**: Without `TASTECODE_REQUIRE_FLUTTER_CLIENT=1`, old clients continue working
- **Tunnel-safe**: Even if someone intercepts headers via cloudflared tunnel, nonce prevents replay

## Files to Modify/Create
- [ ] `go/internal/webui/client_signature.go` (NEW)
- [ ] `go/internal/webui/server.go` (middleware chain)
- [ ] `go/internal/webui/auth_pairing_handlers.go` (client sig as auth method)
- [ ] `clients/flutter/tastecode_ui/lib/src/data/client_signature.dart` (NEW)
- [ ] `clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart` (_TasteCodeAuthClient)
- [ ] `clients/flutter/tastecode_ui/lib/src/license/license_api_client.dart` (headers)
- [ ] `scripts/restart_runtime_and_web.sh` (add env vars)
- [ ] `scripts/restart_tastecode_codes.sh` (add env vars)