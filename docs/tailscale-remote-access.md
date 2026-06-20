# Tailscale Remote Access

TasteCode can join a tailnet from the Go runtime with `tsnet` and can optionally
read tailnet inventory through the Tailscale API.

## Runtime Tags

Use these Tailscale tags in the tailnet policy:

- `tag:tastecode-runtime` for normal TasteCode runtime nodes.
- `tag:tastecode-agent` for autonomous or worker-lane nodes.
- `tag:tastecode-monitor` for monitor/coordinator nodes.

TasteCode team and project labels are not Tailscale identities. When a runtime
has labels such as `team=ops` or `project=api`, the policy preview reports
optional correlation tags such as `tag:tastecode-team-ops` and
`tag:tastecode-project-api`. The runtime only treats those as assignable when
the policy declares the tag and its `tagOwners` allow assignment by the
configured runtime tag.

Example policy fragment:

```json
{
  "groups": {
    "group:tastecode-admins": ["dev@example.com"]
  },
  "tagOwners": {
    "tag:tastecode-runtime": ["group:tastecode-admins"],
    "tag:tastecode-agent": ["tag:tastecode-runtime"],
    "tag:tastecode-monitor": ["group:tastecode-admins"],
    "tag:tastecode-team-ops": ["tag:tastecode-runtime"]
  },
  "acls": [
    {
      "action": "accept",
      "src": ["group:tastecode-admins"],
      "dst": ["tag:tastecode-runtime:8765", "tag:tastecode-monitor:8775"]
    }
  ]
}
```

## OAuth Scopes

For read-only device, user, key, settings, and policy preview views, configure a
Tailscale OAuth client with `all:read`. Tailscale documents `all:read` as
tailnet read-only access, while `devices:core` permits device writes such as
authorization, removal, and tag changes.

Only add write scopes when the deployment intentionally enables mutation routes:

- Device authorization, deletion, rename, tag, key-expiry, and route changes:
  add the Tailscale device-management write scope your tenant grants for those
  endpoints, commonly `devices:core`.
- Auth key creation/deletion: add `auth_keys` and restrict the OAuth client to
  the tags it may mint.
- Policy writes: add the current Tailscale policy-file write scope for your
  tenant and keep ETag protection enabled.

Reference the current Tailscale Trust Credentials and OAuth client docs before
granting production credentials:

- https://tailscale.com/docs/reference/trust-credentials
- https://tailscale.com/kb/1215/oauth-clients

## Public Funnel

`tailscale.allowFunnel` is off by default. When enabled, TasteCode uses
Tailscale Funnel and the runtime API served through the tailnet listener requires
pairing-token authentication. Funnel still depends on Tailscale account policy:
HTTPS and Funnel must be enabled in the admin console, the node must authenticate
successfully, and the selected Funnel port must be allowed by Tailscale.

## Live Smoke Test

Live tests are skipped by default. To run them, provide:

- `TASTECODE_TAILSCALE_LIVE=1`
- `TASTECODE_TAILSCALE_TAILNET`
- `TASTECODE_TAILSCALE_AUTHKEY`
- `TASTECODE_TAILSCALE_OAUTH_CLIENT_ID`
- `TASTECODE_TAILSCALE_OAUTH_CLIENT_SECRET`

Then run:

```bash
go test ./internal/tailnet -run TestLiveTailscaleRuntimeAndAdminIntegration
```
