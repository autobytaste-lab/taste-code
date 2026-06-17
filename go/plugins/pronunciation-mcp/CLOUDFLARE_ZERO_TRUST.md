# Cloudflare Zero Trust — Pronunciation MCP

This document explains how to secure the Pronunciation MCP plugin using [Cloudflare Zero Trust](https://www.cloudflare.com/zero-trust/) and [Cloudflare Tunnel](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/).

## Architecture

```
Internet ─→ Cloudflare Edge ─→ Cloudflare Tunnel ─→ pronunciation-mcp
                │                                      │
            Zero Trust                              App validates
           (SSO / Service Auth)                    JWT / headers
                │
            Users:
            - Browser: SSO login (Google, GitHub, etc.)
            - API: Service Token (machine-to-machine)
```

## Quick Start

### 1. Create a Cloudflare Tunnel

```bash
# Install cloudflared
brew install cloudflare/cloudflare/cloudflared

# Authenticate
cloudflared tunnel login

# Create a tunnel
cloudflared tunnel create pronunciation-tunnel

# Route to a domain
cloudflared tunnel route dns pronunciation-tunnel pronunciation.yourdomain.com
```

### 2. Set Up Cloudflare Access (SSO for Users)

1. Go to **Cloudflare Zero Trust Dashboard** → **Access** → **Applications**
2. Create a **Self-hosted** application
3. Set the **Application domain** to `pronunciation.yourdomain.com`
4. Configure your identity provider (Google, GitHub, Okta, OneLogin, etc.)
5. Create an **Access policy** (e.g., "Allow @yourcompany.com" or specific groups)
6. Note the **Application Audience (AUD) Tag** — you'll need it below

### 3. Create a Service Token (for API Clients)

1. In the Access application, go to **Create Service Token**
2. Generate a token with a name like `pronunciation-api`
3. Save the **Client ID** and **Client Secret** — these are shown only once

### 4. Configure the Plugin

#### Environment Variables (Docker / docker-compose)

```bash
# Auth mode: cloudflare (SSO only), hybrid (SSO + Basic Auth fallback), basic
PRONUNCIATION_AUTH_MODE=cloudflare

# Cloudflare Access Auth Domain (without .cloudflareaccess.com suffix)
PRONUNCIATION_CF_ACCESS_AUTH_DOMAIN=pronunciation

# Policy Audience Tag from Cloudflare Access application
PRONUNCIATION_CF_POLICY_AUDIENCE=3a4b5c6d7e8f9a0b1c2d3e4f

# Service Token (for API clients)
PRONUNCIATION_CF_SERVICE_TOKEN_ID=abc123.def456
PRONUNCIATION_CF_SERVICE_TOKEN_SECRET=supersecret

# Trust proxy headers (X-Forwarded-For, CF-Connecting-IP)
PRONUNCIATION_CF_TRUST_PROXY=1
```

#### config.json

```json
{
  "auth": {
    "mode": "cloudflare",
    "cloudflare": {
      "access_auth_domain": "pronunciation",
      "policy_audience": "3a4b5c6d7e8f9a0b1c2d3e4f",
      "service_token_id": "abc123.def456",
      "service_token_secret": "supersecret",
      "trust_proxy": true
    }
  }
}
```

### 5. Run with Cloudflare Tunnel

```bash
# Using docker-compose (recommended)
CLOUDFLARE_TUNNEL_TOKEN=eyJ... \
PRONUNCIATION_AUTH_MODE=cloudflare \
PRONUNCIATION_CF_ACCESS_AUTH_DOMAIN=pronunciation \
PRONUNCIATION_CF_POLICY_AUDIENCE=3a4b5c6d7e8f9a0b1c2d3e4f \
PRONUNCIATION_CF_SERVICE_TOKEN_ID=abc123.def456 \
PRONUNCIATION_CF_SERVICE_TOKEN_SECRET=supersecret \
PRONUNCIATION_CF_TRUST_PROXY=1 \
docker compose -f docker-compose.cloudflare-tunnel.yml up -d

# Or with dev.sh (development)
CLOUDFLARE_TOKEN=eyJ... \
PRONUNCIATION_AUTH_MODE=cloudflare \
PRONUNCIATION_CF_ACCESS_AUTH_DOMAIN=pronunciation \
PRONUNCIATION_CF_POLICY_AUDIENCE=3a4b5c6d7e8f9a0b1c2d3e4f \
PRONUNCIATION_CF_SERVICE_TOKEN_ID=abc123.def456 \
PRONUNCIATION_CF_SERVICE_TOKEN_SECRET=supersecret \
PRONUNCIATION_CF_TRUST_PROXY=1 \
./dev.sh
```

## Authentication Methods

The plugin supports three authentication modes:

### Mode 1: `basic` (Default)

Standard HTTP Basic Authentication with SHA-256 password hashing. Works without Cloudflare. Suitable for LAN/deployment behind VPN.

### Mode 2: `cloudflare` (Recommended)

Cloudflare Access handles all authentication at the edge. The plugin validates:

1. **Cf-Access-Jwt-Assertion** — JWT signed by Cloudflare, verified using the JWKS endpoint
2. **Cf-Access-Authenticated-User-Email** header — trusted because Cloudflare sets it after successful auth
3. **Service Token** — `Cf-Access-Client-Id` + `Cf-Access-Client-Secret` headers

### Mode 3: `hybrid`

Accepts both Basic Auth (for legacy clients) and Cloudflare Access (for modern SSO). Useful during migration.

## Trust Proxy

When `PRONUNCIATION_CF_TRUST_PROXY=1` (or `auth.cloudflare.trust_proxy=true`):

- **X-Forwarded-For**: The leftmost IP is used for IP allowlist checks
- **CF-Connecting-IP**: Fallback if X-Forwarded-For is empty
- **True-Client-IP**: Additional fallback
- **X-Forwarded-Proto**: Used for same-origin detection behind Cloudflare

This is **required** when running behind Cloudflare Tunnel, because `RemoteAddr` will always be the tunnel IP.

## Required Cloudflare Zero Trust Plan

Cloudflare Zero Trust is available on:

| Plan | Features |
|------|----------|
| **Free** | Up to 50 users, basic Access policies, email/OTP/MFA |
| **Standard** | Unlimited users, IdP integration, device posture |
| **Enterprise** | All features, custom certificates, dedicated support |

The Pronunciation MCP plugin works with any plan.

## Health Endpoint

The `/health` endpoint is **always public** (no auth required). It returns HTTP 200 with `{"success": true, "data": {"status": "ok"}}`. Use this for Cloudflare Tunnel health checks.

## Security

### Defense in Depth

The plugin applies multiple layers of security, even behind Cloudflare:

1. **Network Layer**: IP CIDR allowlist (optional)
2. **Request Layer**: Token-bucket rate limiting (10/s API, 2/s audio)
3. **Application Layer**: JWT validation / HTTP Basic Auth
4. **Response Layer**: CSP, HSTS, X-Frame-Options, X-Content-Type-Options

### JWT Validation

When using Cloudflare Access SSO, the plugin validates the JWT by:

1. Fetching the JWKS from `https://<auth-domain>.cloudflareaccess.com/cdn-cgi/access/certs`
2. Caching public keys for 1 hour
3. Validating the RSA signature (RS256 / RS384 / RS512)
4. Verifying `iss` (issuer), `aud` (audience), `exp` (expiration), `nbf` (not-before)

### Request Logging

All authentication failures are logged to stderr:

```
[PRONUNCIATION] 2025-06-17T12:00:00Z | POST /check | 401 | user=cf:user@example.com | ip=203.0.113.1 | ua=Mozilla/5.0
```

Cloudflare-authenticated users are logged as `cf:<email>` or `cf:<id>`.

## Troubleshooting

### Problem: JWT validation failing

```bash
# Check that the auth domain is resolvable
curl -s https://pronunciation.cloudflareaccess.com/cdn-cgi/access/certs | jq '.keys[0].kid'

# Check the audience tag matches
echo $PRONUNCIATION_CF_POLICY_AUDIENCE
```

### Problem: All requests return 403 IP_FORBIDDEN

```bash
# Make sure trust_proxy is enabled when behind Cloudflare Tunnel
# Without trust_proxy, the server sees the tunnel IP, not the real client IP.
PRONUNCIATION_CF_TRUST_PROXY=1

# Or add the tunnel IP to allowed_ips
PRONUNCIATION_HTTP_ALLOWED_IPS="0.0.0.0/0"
```

### Problem: 401 AUTH_NOT_CONFIGURED

```bash
# You need either basic auth or Cloudflare config
PRONUNCIATION_AUTH_USERNAME=teacher
PRONUNCIATION_AUTH_PASSWORD_SHA256=$(echo -n "your-password" | shasum -a 256 | awk '{print $1}')
```

## References

- [Cloudflare Zero Trust Documentation](https://developers.cloudflare.com/cloudflare-one/)
- [Cloudflare Access JWK Endpoint](https://developers.cloudflare.com/cloudflare-one/identity/authorization-cookie/jwt/)
- [Cloudflare Tunnel Documentation](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/)
- [Pronunciation MCP README](./README.md)
