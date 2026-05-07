# Railway Native Deployment

TasteCode should default to provider-owned infrastructure. End users do not need to know what Railway is, create a Railway account, run a CLI, or understand deployment. They receive a live URL and can optionally buy or connect a domain.

## Default: TasteCode-managed infrastructure

TasteCode operates Railway under a TasteCode-owned workspace/account and sets `RAILWAY_API_TOKEN` in the TasteCode backend or automation runtime.

End-user flow:

1. User clicks **Publish**.
2. TasteCode prepares the app artifact/source and deploys it through Railway API/MCP/CLI from TasteCode-owned infrastructure.
3. TasteCode generates a Railway-provided domain and returns the public URL.
4. User sees: **Your app is live: https://...up.railway.app**.
5. Optional: user buys or connects a custom domain. TasteCode creates the custom-domain entry and shows or automates DNS setup.

In this mode, the built-in `railway` tool uses `RAILWAY_API_TOKEN` and reports `mode: "tastecode_managed"` from `{"action":"status"}`.

Billing boundary:

- TasteCode pays Railway and controls infrastructure.
- The user pays TasteCode for hosting, usage, or subscription.
- The user only pays a registrar/DNS provider if they want a custom domain.
- Railway credentials are never exposed to the end user.

## Custom domains

Railway can generate a free `*.up.railway.app` service domain and supports custom domains with automatic SSL. Custom domains require DNS records at the user's DNS provider. TasteCode should hide the Railway details and show a simple domain flow:

1. Search or enter a domain.
2. Buy through a registrar integration, or connect an existing domain.
3. TasteCode adds the custom domain to Railway.
4. TasteCode configures DNS automatically through a registrar/DNS integration when possible.
5. If automation is not possible, TasteCode shows exact DNS records and verifies until the domain is live.

Railway's API domain surface supports service domains, custom domains, availability checks, DNS configuration, and status checks.

## Optional: BYO Railway OAuth

The user-owned Railway path is still useful for advanced users, agencies, or enterprise customers who want their own cloud account. It should not be the default non-technical flow.

BYO flow:

1. TasteCode shows **Connect Railway & Deploy**.
2. TasteCode calls the `railway` tool with `{"action":"begin_auth"}`.
3. The user opens the returned `auth_url`, logs into Railway, selects the workspace or project access, and adds billing in Railway when Railway requires it.
4. Railway redirects to the registered callback with a short-lived `code`.
5. TasteCode calls `{"action":"exchange_code","code":"..."}`.
6. TasteCode calls Railway GraphQL through `{"action":"graphql", ...}` to create or link projects, configure services, set variables, deploy, create domains, and read logs.

## Runtime tool

The built-in `railway` tool supports:

- `mcp_config`: return a ready-to-copy MCP server config for the official Railway MCP server (`npx -y @railway/mcp-server`) plus prerequisites and auth-mode guidance.
- `status`: check whether TasteCode-managed `RAILWAY_API_TOKEN` or BYO OAuth is available.
- `begin_auth`: generate a Railway OAuth URL with PKCE for BYO Railway.
- `exchange_code`: exchange Railway's callback code for BYO tokens and store them under `.tastecode/railway-auth.json`.
- `refresh`: rotate the BYO access token with the stored refresh token.
- `me`: fetch the connected Railway user profile.
- `graphql`: execute Railway Public API GraphQL queries/mutations.
- `clear_auth`: remove stored BYO Railway auth.

Automation should prefer TasteCode-managed `RAILWAY_API_TOKEN` for non-technical deployments. The Railway MCP server remains useful for discovery and interactive deployment operations, but the end-user product should expose only publish status, live URL, logs when helpful, and domain setup.
